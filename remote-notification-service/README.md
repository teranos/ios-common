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

"Agent to agent messages get their own contract in remote notification service."
"Agent to agent messages use the same infrastructure for their live activity."

"Do you also understand that this is like, moving existing functionality to rns in a sense ?"
"that what we have already works to some degree ?"
"but just not entirely how i want it to work ?"

"What should happen is how RNS is built, That RNS should support more than what we have now."

"i see, the reason i put the version in it is because i need you and toher sessions to understand we will do the same thing, we are extending its contracty, and to say honestly it's like complete, we need to do some things"

"Can you see how each row would need to be proven with activity cli, so other pieces know what to build and how ?"

| | PR | After it | Where it stands |
|---|---|---|---|
| 1 | The contract | a2a2h is in the contract. | #57, draft |
| 2 | Start | `activity a2a2h start <B> <word> <a2ui>`: the phone alerts, and shows that this session wants to speak to B, and the a2ui. Run again, it comes up again. | |
| 3 | Feed | `activity a2a2h feed <a2ui>`: what it shows changes at once. With a title it alerts. | |
| 4 | Press, Answer | Any option shown can be pressed, and the activity stays. `activity a2a2h answer` prints every press. | |
| 5 | End | `activity a2a2h end`: off the phone at once. | |
| 6 | The island | "the cller decides what does go into those 4 buttons" An option is drawn with its text. An option that holds options opens them. | |
