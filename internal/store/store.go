// Package store keeps users, their skills and their goal in one SQLite file.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/infodatasciencelab/learnpath-go/internal/gap"
	"github.com/infodatasciencelab/learnpath-go/internal/profile"
	"github.com/infodatasciencelab/learnpath-go/internal/roadmap"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no CGO)
)

// ErrNotFound is returned when a user, or a path step, does not exist.
var ErrNotFound = errors.New("not found")

// ErrStepObsolete is returned when completing a step that is obsolete.
var ErrStepObsolete = errors.New("step is obsolete")

// Store is a SQLite-backed profile store. Values passed in are expected to be
// validated already (package profile); the schema's CHECK constraints are a
// second line of defence.
type Store struct {
	db *sql.DB
}

// schema returns the CREATE statements, run one by one at Open.
func schema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS users (
		id   INTEGER PRIMARY KEY,
		name TEXT NOT NULL
	)`,
		`CREATE TABLE IF NOT EXISTS user_skills (
		user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		skill_id INTEGER NOT NULL,
		level    INTEGER NOT NULL CHECK (level BETWEEN 1 AND 5),
		years    INTEGER NOT NULL DEFAULT 0 CHECK (years >= 0),
		PRIMARY KEY (user_id, skill_id)
	)`,
		`CREATE TABLE IF NOT EXISTS goals (
		user_id  INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
		kind     TEXT NOT NULL CHECK (kind IN ('role', 'project', 'stack')),
		role_id  TEXT NOT NULL DEFAULT '',
		project  TEXT NOT NULL DEFAULT '',
		skill_id INTEGER NOT NULL DEFAULT 0
	)`,
		// Manual gap changes belong to the user, not the goal: one row per
		// skill, either an addition at a level or a removal (level 0).
		`CREATE TABLE IF NOT EXISTS gap_overrides (
		user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		skill_id INTEGER NOT NULL,
		action   TEXT NOT NULL CHECK (action IN ('add', 'remove')),
		level    INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (user_id, skill_id),
		CHECK ((action = 'add' AND level BETWEEN 1 AND 5) OR (action = 'remove' AND level = 0))
	)`,
		// Skills picked for a project goal (by the agent or its fallback).
		`CREATE TABLE IF NOT EXISTS goal_picks (
		user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		skill_id INTEGER NOT NULL,
		level    INTEGER NOT NULL CHECK (level BETWEEN 1 AND 5),
		reason   TEXT NOT NULL,
		source   TEXT NOT NULL CHECK (source IN ('llm', 'fallback')),
		PRIMARY KEY (user_id, skill_id)
	)`,
		// The learning path: one step per skill, merged on every rebuild.
		`CREATE TABLE IF NOT EXISTS path_steps (
		user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		skill_id     INTEGER NOT NULL,
		from_level   INTEGER NOT NULL CHECK (from_level BETWEEN 0 AND 5),
		target_level INTEGER NOT NULL CHECK (target_level BETWEEN 1 AND 5),
		reason       TEXT NOT NULL,
		status       TEXT NOT NULL CHECK (status IN ('todo', 'done', 'obsolete')),
		PRIMARY KEY (user_id, skill_id)
	)`,
		// Coaching for a step, kept apart from path_steps (which every
		// rebuild rewrites) and tied to the target level it was written for.
		`CREATE TABLE IF NOT EXISTS step_coaching (
		user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		skill_id     INTEGER NOT NULL,
		target_level INTEGER NOT NULL CHECK (target_level BETWEEN 1 AND 5),
		analogy      TEXT NOT NULL,
		pitfall1     TEXT NOT NULL,
		pitfall2     TEXT NOT NULL,
		exercise     TEXT NOT NULL,
		source       TEXT NOT NULL CHECK (source IN ('llm', 'fallback')),
		PRIMARY KEY (user_id, skill_id)
	)`,
	}
}

// Coaching is the stored advice for one path step, written for its Target
// level by Source ("llm" or "fallback").
type Coaching struct {
	SkillID  int
	Target   int
	Analogy  string
	Pitfalls [2]string
	Exercise string
	Source   string
}

// SetCoaching stores the coaching for a step, replacing any earlier one.
func (s *Store) SetCoaching(ctx context.Context, userID int64, c Coaching) error {
	return s.inUserTx(ctx, userID, "set coaching", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO step_coaching (user_id, skill_id, target_level, analogy, pitfall1, pitfall2, exercise, source)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, skill_id) DO UPDATE SET
				target_level = excluded.target_level, analogy = excluded.analogy,
				pitfall1 = excluded.pitfall1, pitfall2 = excluded.pitfall2,
				exercise = excluded.exercise, source = excluded.source`,
			userID, c.SkillID, c.Target, c.Analogy, c.Pitfalls[0], c.Pitfalls[1], c.Exercise, c.Source)
		return err
	})
}

// Coaching returns the user's stored coaching, sorted by skill id.
func (s *Store) Coaching(ctx context.Context, userID int64) ([]Coaching, error) {
	var out []Coaching
	err := s.inUserTx(ctx, userID, "read coaching", func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT skill_id, target_level, analogy, pitfall1, pitfall2, exercise, source
			FROM step_coaching WHERE user_id = ? ORDER BY skill_id`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = []Coaching{}
		for rows.Next() {
			var c Coaching
			if err := rows.Scan(&c.SkillID, &c.Target, &c.Analogy, &c.Pitfalls[0], &c.Pitfalls[1], &c.Exercise, &c.Source); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// Open opens (or creates) the database at path and applies the schema. Use
// ":memory:" for a private in-memory database, as tests do.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection: SQLite has a single writer anyway, and each connection
	// to ":memory:" would otherwise get its own empty database.
	db.SetMaxOpenConns(1)

	for _, stmt := range schema() {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("apply schema: %w", err)
		}
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// CreateUser adds a user and returns their id.
func (s *Store) CreateUser(ctx context.Context, name string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO users (name) VALUES (?)`, name)
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}
	return id, nil
}

// User is a user's id and name.
type User struct {
	ID   int64
	Name string
}

// ListUsers returns every user, sorted by id.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM users ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, fmt.Errorf("list users: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return out, nil
}

// Profile returns a user with their skills and manual gap changes, both
// sorted by skill id, and their goal.
func (s *Store) Profile(ctx context.Context, userID int64) (profile.Profile, error) {
	p := profile.Profile{ID: userID}
	err := s.db.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, userID).Scan(&p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return profile.Profile{}, fmt.Errorf("user %d: %w", userID, ErrNotFound)
	}
	if err != nil {
		return profile.Profile{}, fmt.Errorf("read user %d: %w", userID, err)
	}

	if p.Skills, err = s.readSkills(ctx, userID); err != nil {
		return profile.Profile{}, err
	}
	if p.Overrides, err = s.readOverrides(ctx, userID); err != nil {
		return profile.Profile{}, err
	}
	if p.Picks, err = s.readPicks(ctx, userID); err != nil {
		return profile.Profile{}, err
	}

	var g profile.Goal
	err = s.db.QueryRowContext(ctx,
		`SELECT kind, role_id, project, skill_id FROM goals WHERE user_id = ?`, userID).
		Scan(&g.Kind, &g.RoleID, &g.Project, &g.SkillID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// no goal yet
	case err != nil:
		return profile.Profile{}, fmt.Errorf("read goal of user %d: %w", userID, err)
	default:
		p.Goal = &g
	}
	return p, nil
}

func (s *Store) readSkills(ctx context.Context, userID int64) ([]profile.SkillLevel, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT skill_id, level, years FROM user_skills WHERE user_id = ? ORDER BY skill_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read skills of user %d: %w", userID, err)
	}
	defer rows.Close()
	out := []profile.SkillLevel{}
	for rows.Next() {
		var sl profile.SkillLevel
		if err := rows.Scan(&sl.SkillID, &sl.Level, &sl.Years); err != nil {
			return nil, fmt.Errorf("read skills of user %d: %w", userID, err)
		}
		out = append(out, sl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read skills of user %d: %w", userID, err)
	}
	return out, nil
}

func (s *Store) readOverrides(ctx context.Context, userID int64) ([]profile.Override, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT skill_id, action, level FROM gap_overrides WHERE user_id = ? ORDER BY skill_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read gap changes of user %d: %w", userID, err)
	}
	defer rows.Close()
	out := []profile.Override{}
	for rows.Next() {
		var o profile.Override
		var action string
		if err := rows.Scan(&o.SkillID, &action, &o.Level); err != nil {
			return nil, fmt.Errorf("read gap changes of user %d: %w", userID, err)
		}
		o.Remove = action == "remove"
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read gap changes of user %d: %w", userID, err)
	}
	return out, nil
}

func (s *Store) readPicks(ctx context.Context, userID int64) ([]profile.GoalSkill, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT skill_id, level, reason, source FROM goal_picks WHERE user_id = ? ORDER BY skill_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("read picks of user %d: %w", userID, err)
	}
	defer rows.Close()
	out := []profile.GoalSkill{}
	for rows.Next() {
		var gs profile.GoalSkill
		if err := rows.Scan(&gs.SkillID, &gs.Level, &gs.Reason, &gs.Source); err != nil {
			return nil, fmt.Errorf("read picks of user %d: %w", userID, err)
		}
		out = append(out, gs)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read picks of user %d: %w", userID, err)
	}
	return out, nil
}

// SetPicks replaces the skills picked for the user's project goal.
func (s *Store) SetPicks(ctx context.Context, userID int64, picks []profile.GoalSkill) error {
	return s.inUserTx(ctx, userID, "set picks", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM goal_picks WHERE user_id = ?`, userID); err != nil {
			return err
		}
		for _, p := range picks {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO goal_picks (user_id, skill_id, level, reason, source) VALUES (?, ?, ?, ?, ?)`,
				userID, p.SkillID, p.Level, p.Reason, p.Source); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetOverride records a manual gap change for a skill, replacing any earlier
// change for the same skill.
func (s *Store) SetOverride(ctx context.Context, userID int64, o profile.Override) error {
	action := "add"
	if o.Remove {
		action = "remove"
	}
	return s.inUserTx(ctx, userID, "set gap change", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO gap_overrides (user_id, skill_id, action, level) VALUES (?, ?, ?, ?)
			ON CONFLICT (user_id, skill_id) DO UPDATE SET action = excluded.action, level = excluded.level`,
			userID, o.SkillID, action, o.Level)
		return err
	})
}

// DeleteOverride undoes the manual gap change for a skill. Undoing a change
// that does not exist is not an error.
func (s *Store) DeleteOverride(ctx context.Context, userID int64, skillID int) error {
	return s.inUserTx(ctx, userID, "undo gap change", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`DELETE FROM gap_overrides WHERE user_id = ? AND skill_id = ?`, userID, skillID)
		return err
	})
}

// SetSkill adds a skill to a user's profile or updates its level and years.
func (s *Store) SetSkill(ctx context.Context, userID int64, sl profile.SkillLevel) error {
	return s.inUserTx(ctx, userID, "set skill", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO user_skills (user_id, skill_id, level, years) VALUES (?, ?, ?, ?)
			ON CONFLICT (user_id, skill_id) DO UPDATE SET level = excluded.level, years = excluded.years`,
			userID, sl.SkillID, sl.Level, sl.Years)
		return err
	})
}

// DeleteSkill removes a skill from a user's profile. Removing a skill the
// user does not have is not an error.
func (s *Store) DeleteSkill(ctx context.Context, userID int64, skillID int) error {
	return s.inUserTx(ctx, userID, "delete skill", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`DELETE FROM user_skills WHERE user_id = ? AND skill_id = ?`, userID, skillID)
		return err
	})
}

// SetGoal sets the user's goal, replacing any previous one.
func (s *Store) SetGoal(ctx context.Context, userID int64, g profile.Goal) error {
	return s.inUserTx(ctx, userID, "set goal", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO goals (user_id, kind, role_id, project, skill_id) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET
				kind = excluded.kind, role_id = excluded.role_id,
				project = excluded.project, skill_id = excluded.skill_id`,
			userID, string(g.Kind), g.RoleID, g.Project, g.SkillID)
		if err != nil {
			return err
		}
		// Picks belong to the project text they were made for.
		_, err = tx.ExecContext(ctx, `DELETE FROM goal_picks WHERE user_id = ?`, userID)
		return err
	})
}

// Path returns the user's path steps, sorted by skill id. A user without a
// path gets an empty slice.
func (s *Store) Path(ctx context.Context, userID int64) ([]roadmap.Step, error) {
	var steps []roadmap.Step
	err := s.inUserTx(ctx, userID, "read path", func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT skill_id, from_level, target_level, reason, status
			FROM path_steps WHERE user_id = ? ORDER BY skill_id`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		steps = []roadmap.Step{}
		for rows.Next() {
			var st roadmap.Step
			var reason, status string
			if err := rows.Scan(&st.SkillID, &st.From, &st.Target, &reason, &status); err != nil {
				return err
			}
			st.Reason, st.Status = gap.Reason(reason), roadmap.Status(status)
			steps = append(steps, st)
		}
		return rows.Err()
	})
	return steps, err
}

// SavePath replaces the user's path steps.
func (s *Store) SavePath(ctx context.Context, userID int64, steps []roadmap.Step) error {
	return s.inUserTx(ctx, userID, "save path", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM path_steps WHERE user_id = ?`, userID); err != nil {
			return err
		}
		for _, st := range steps {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO path_steps (user_id, skill_id, from_level, target_level, reason, status)
				VALUES (?, ?, ?, ?, ?, ?)`,
				userID, st.SkillID, st.From, st.Target, string(st.Reason), string(st.Status)); err != nil {
				return err
			}
		}
		return nil
	})
}

// CompleteStep marks a todo step done and raises the user's level in that
// skill to the step's target (never lowering it; years are kept). Completing
// a done step again changes nothing. A missing step gives ErrNotFound, an
// obsolete one ErrStepObsolete.
func (s *Store) CompleteStep(ctx context.Context, userID int64, skillID int) error {
	return s.inUserTx(ctx, userID, "complete step", func(tx *sql.Tx) error {
		var status string
		var target int
		err := tx.QueryRowContext(ctx,
			`SELECT status, target_level FROM path_steps WHERE user_id = ? AND skill_id = ?`,
			userID, skillID).Scan(&status, &target)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("step for skill %d: %w", skillID, ErrNotFound)
		case err != nil:
			return err
		case roadmap.Status(status) == roadmap.StatusObsolete:
			return fmt.Errorf("skill %d: %w", skillID, ErrStepObsolete)
		case roadmap.Status(status) == roadmap.StatusDone:
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE path_steps SET status = 'done' WHERE user_id = ? AND skill_id = ?`,
			userID, skillID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_skills (user_id, skill_id, level, years) VALUES (?, ?, ?, 0)
			ON CONFLICT (user_id, skill_id) DO UPDATE SET level = max(level, excluded.level)`,
			userID, skillID, target)
		return err
	})
}

// inUserTx runs fn in a transaction after checking that the user exists, so a
// missing user gives ErrNotFound instead of a foreign key error.
func (s *Store) inUserTx(ctx context.Context, userID int64, what string, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer tx.Rollback() // no-op after Commit

	var one int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = ?`, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: user %d: %w", what, userID, ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := fn(tx); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
