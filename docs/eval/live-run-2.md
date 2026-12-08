## Run 2: the revised prompt

Model `claude-haiku-5-5`; 12 of 12 cases answered by the model, the rest by the fallback. 50 model turns, 50 API calls (retries included; cap 50), 1m20.8s in total.

| Cases | n | Agent recall | Agent precision | Fallback recall | Fallback precision |
|---|---|---|---|---|---|
| explicit | 8 | 0.97 | 0.94 | 0.97 | 0.97 |
| implied | 4 | 1.00 | 0.82 | 0.00 | 0.00 |
| all | 12 | 0.98 | 0.90 | 0.65 | 0.65 |

| Case | Implied | Source | Turns | Time | Agent R / P | Fallback R / P | Agent missed | Agent unwanted |
|---|---|---|---|---|---|---|---|---|
| banking backend | false | llm | 4 | 7.1 s | 0.75 / 0.67 | 0.75 / 0.80 | RabbitMQ | Automation Testing, Mobile |
| realtime chat in go | false | llm | 4 | 5.9 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| rag assistant | false | llm | 5 | 6.3 s | 1.00 / 0.88 | 1.00 / 1.00 |  | Data Engineering |
| next.js shop | false | llm | 5 | 8.9 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| cross-platform mobile app | false | llm | 4 | 6.4 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| infrastructure as code | false | llm | 3 | 5.0 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| data dashboard | false | llm | 4 | 4.9 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| enterprise java service | false | llm | 3 | 5.5 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| containers and pipeline | true | llm | 4 | 6.6 s | 1.00 / 1.00 | 0.00 / 0.00 |  |  |
| docs chatbot | true | llm | 5 | 10.9 s | 1.00 / 0.80 | 0.00 / 0.00 |  | Docker, React.js |
| native iPhone app | true | llm | 5 | 6.8 s | 1.00 / 0.83 | 0.00 / 0.00 |  | Data Engineering |
| browser tests in CI | true | llm | 4 | 6.5 s | 1.00 / 0.67 | 0.00 / 0.00 |  | DevOps |

| Case | Agent picks (level) |
|---|---|
| banking backend | PostgreSQL (4), Kubernetes (3), DevOps (3), REST API (4), Mobile (2), Automation Testing (3) |
| realtime chat in go | JavaScript (3), React.js (3), Redis (3), Golang (4), API (3) |
| rag assistant | Python (3), Data Engineering (2), REST API (3), FastAPI (3), OpenAI API (3), Prompt Engineering (3), RAG (4), AI Engineering (3) |
| next.js shop | React.js (3), MongoDB (3), CSS (3), TypeScript (4), Node.js (3), Next.js (4), Tailwind (3), REST API (3), NoSQL (2) |
| cross-platform mobile app | Flutter (4), Android (2), iOS (2), Firebase (3), Dart (4), Mobile (3), NoSQL (3) |
| infrastructure as code | AWS (4), AWS Lambda (3), AWS S3 (3), Terraform (4), DevOps (3), GitHub Actions (4) |
| data dashboard | MySQL (3), Python (3), Microsoft Power BI (3), Pandas (3), Data Engineering (3), Data Analytics (3) |
| enterprise java service | Java (4), Microservices (3), Jenkins (3), Spring Boot (4), SQL (3), Oracle (3), DevOps (2), REST API (4), Automation Testing (3), Playwright (3) |
| containers and pipeline | Docker (4), Microservices (4), Kubernetes (4), DevOps (4), REST API (3) |
| docs chatbot | React.js (2), Docker (2), Python (3), REST API (3), Machine Learning (2), FastAPI (3), Prompt Engineering (3), LangChain (2), RAG (4), AI Engineering (3) |
| native iPhone app | iOS (4), Data Engineering (2), API (3), SQLite (3), REST API (3), Mobile (3) |
| browser tests in CI | DevOps (2), Automation Testing (4), Playwright (3) |
