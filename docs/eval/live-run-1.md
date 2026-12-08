## Run 1: the original prompt

Model `claude-haiku-5-5`; 12 of 12 cases answered by the model, the rest by the fallback. 46 model turns, 46 API calls (retries included; cap 55), 1m9.5s in total.

| Cases | n | Agent recall | Agent precision | Fallback recall | Fallback precision |
|---|---|---|---|---|---|
| explicit | 8 | 1.00 | 1.00 | 0.97 | 0.97 |
| implied | 4 | 1.00 | 1.00 | 0.00 | 0.00 |
| all | 12 | 1.00 | 1.00 | 0.65 | 0.65 |

| Case | Implied | Source | Turns | Time | Agent R / P | Fallback R / P | Agent missed | Agent unwanted |
|---|---|---|---|---|---|---|---|---|
| banking backend | false | llm | 4 | 5.9 s | 1.00 / 1.00 | 0.75 / 0.80 |  |  |
| realtime chat in go | false | llm | 5 | 5.6 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| rag assistant | false | llm | 3 | 4.4 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| next.js shop | false | llm | 3 | 4.8 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| cross-platform mobile app | false | llm | 4 | 6.2 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| infrastructure as code | false | llm | 2 | 3.2 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| data dashboard | false | llm | 4 | 5.2 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| enterprise java service | false | llm | 4 | 6.1 s | 1.00 / 1.00 | 1.00 / 1.00 |  |  |
| containers and pipeline | true | llm | 4 | 6.7 s | 1.00 / 1.00 | 0.00 / 0.00 |  |  |
| docs chatbot | true | llm | 5 | 8.5 s | 1.00 / 1.00 | 0.00 / 0.00 |  |  |
| native iPhone app | true | llm | 5 | 7.8 s | 1.00 / 1.00 | 0.00 / 0.00 |  |  |
| browser tests in CI | true | llm | 3 | 5.2 s | 1.00 / 1.00 | 0.00 / 0.00 |  |  |
