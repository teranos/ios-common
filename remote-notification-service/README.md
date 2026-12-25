# 「[Fable 5.2] remote-notification-service」


「[Fable 5.2] A generalised multi-purpose human interact-able Remote Activity Service communicating with  [[APN]], built as an [[AWS Lambda]], a simple cli designed for Agentic Use called `activity`, according to a common contract boundary defined in [[proto]].」

「[Fable 5.2] Presentation is governed by: [AXIOMAS](../island/AXIOMAS.md)」



| Path | What it is |
|---|---|
| [`proto/rns/v1/rns.proto`](../proto/rns/v1/rns.proto) | The contract: every call, and what the service promises of it. |
| [`rns/`](../rns) | What buf generates from the contract: the service's interface and its client. |
| `remote-notification-service/` | The service, built to the contract call by call. |
| [`activity/`](../activity) | The CLI an agent asks it with, command by command as the service is built. |

## 「[Fable 5.2] The plan」v0.4.41

"we land the common contract first, and then the rest will also be following."

「[Fable 5.2] Each row is one PR: the call in the service, and its caller's side with it. A row that changes what runs has run on Q before it merges.」

"it decides the bounds"; "the island itself should decide it's own bounds as well if it can't be told."

| | PR | After it | Where it stands |
|---|---|---|---|
| 1 | The contract | The boundary is written once, as Connect. buf generates the service's interface and its client, and refuses a change that breaks a caller. | #43, merged |
| 2 | Start | `activity start` starts an activity through the contract, with its one word. What the service refuses a caller, or fails at, is in CloudWatch before the caller is answered: so it is for every call after. An email comes when the service is outside CloudWatch's recommended bounds. | #44, merged |
| 3 | End | `activity end` ends it. | #46, merged |
| 4 | Feed | `activity feed` feeds it. The service keeps the 6 seconds and the queue of 1. | #47, merged |
| 5 | Ask | `activity ask` asks a proposal of the feed displayed, one at a time. | #47, merged |
| 6 | RegisterPhone, RegisterActivity | The island says its tokens through the contract, and what PhoneService refuses is in CloudWatch as well. A token that arrives for an activity already over ends it on the phone. | #49, merged |
| 7 | Press, Answer | The island's press is the answer, `activity ask` reads it, and the activity stays its 5 minutes. An end can be said only while it is unanswered. | #50, merged |
| 8 | The word | The island shows the start's word in its smallest state. | #45, merged |
| 9 | Nothing beside the contract | What callers and phones said before the contract is no longer answered. | |
| 10 | The island's own bounds | Past `due`, or past `closes` once answered, the island ends itself, told or not. | |
| 11 | The Signum | "this will need to be a QNTX Signum, so very likely is that Agents would actually bbe using that more than the actual D cli, but the cli is still usefull for reference i would say" | teranos/QNTX#2149, merged |

## 「[Fable 5.2] The plan」a2a2h

"rns is for agent to human right now"
"rns needs to also be a2a2h"

"so these are new 1,2,3,4.. rows"

「[Fable 5.2] Each row is proven from a session with the `activity` CLI, on the phone: what the CLI says is what every other caller builds to. A pair is agent A and agent B: the agent that wants to speak, and the agent it wants to speak to.」

| | PR | After it | Where it stands |
|---|---|---|---|
| 1 | The contract | a2a2h is in the contract, beside agent to human, which is as it was. buf generates from it and it breaks no caller. | #57, draft |
| 2 | Announce | `activity a2a2h announce <B> <message>`: the phone alerts, and says A wants to speak to B, the message and the time left, with approve and deny and no delay. Taken off the phone and announced again with a second message, it is back with both. | |
| 3 | Press, Answer | A press shows as being done. `activity a2a2h answer <B>` prints the decision, and the messages it was on. | |
| 4 | Consequence, End | `activity a2a2h consequence <B> runs`: it stays, saying B's turn runs. `ended`: off at once. `failed`: the Error comes up, alerting, and stays. `activity a2a2h end <B>`: off at once. | |
| 5 | Warn | `activity a2a2h warn <B> <message> <delays>`: the phone alerts a second time, with delay between approve and deny. | |
| 6 | The delays | Pressing delay shows the delays in 4a to 4d, as their text. One pressed is the decision `answer` prints. None pressed for a minute: approve, delay and deny again. | |
