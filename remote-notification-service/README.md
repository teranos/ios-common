# remote-notification-service


A generalised multi-purpose human interact-able Remote Activity Service communicating with  [[APN]], built as an [[AWS Lambda]], a simple cli designed for Agentic Use called `activity`, according to a common contract boundary defined in [[proto]].

Presentation is governed by: [AXIOMAS](../island/AXIOMAS.md)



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

"Can you see how each row would need to be proven with activity cli, so other pieces know what to build and how ?"

| | PR | After it | Where it stands |
|---|---|---|---|
| 1 | The contract | a2a2h is in the contract. | #57, merged |
| 2 | Start, End | `activity a2a2h start <B> <a2ui>`: the phone alerts, and shows that this session wants to speak to B, and the a2ui. Run again, it comes up again. `activity a2a2h end`: off the phone at once. | #62, merged |
| 3 | Feed | `activity a2a2h feed <a2ui> [<title>]`: what it shows changes at once. With a title it alerts. | #65, merged |
| 4 | Press, Answer | Any option shown can be pressed, and the activity stays. `activity a2a2h answer` prints every press. | #68, merged |
| 5 | The island | "the cller decides what does go into those 4 buttons" As the pictures soft-locked below. An option without a sign is drawn with its text. An option that holds options opens them. "a press should not take it off my phone" | #70, merged |
| 6 | A silent phone | Start answers once the phone has said it has the message. Where it does not say so in 10 seconds: REASON_PHONE_SILENT. | #67, merged |
| 7 | A press is told | A start says where its caller is told, as `tell`. A press is kept, and its caller is told once that there is one; it reads it with Answer. Not told, the phone is answered why. Nobody asks for a press that was not made. | this PR |

"i soft-lock this one"
「[Opus 5.6] The island opened, with send now and cancel: https://claude.ai/artifact/T76fp1mV8HpWjtZMRSrmQM」

"soft-lock the lock screen too"
「[Opus 5.6] The same page, "with the fix": who wants to speak, to whom under it, and the message.」

## 「[Opus 5.6] The plan」Approval

"that an approval rns should be it's own separate thing, that does require face id"
"but the rns contract isnt accomodating for this in a nice quick way"
"we have it, but we have it in a roundabout way."

| | PR | After it | Where it stands |
|---|---|---|---|
| 1 | The contract | Approval is in the contract. | #69, merged |
| 2 | The face | The phone signs an approve only after the person's face, also when it is unlocked. RegisterPhone says the key, and Press takes no approve without it. | #71 |
| 3 | Ask, End | `activity approval ask <word> <question>`: the phone alerts and shows the question, and the command prints `approved`, or `denied` and exits 3. Each run is an asking of its own, under a name the command makes and keeps with the session. `activity approval end`: the one the session asked last is off the phone. | #71 |
| 4 | The island | An approval stands on the phone as [AXIOMAS](../island/AXIOMAS.md) has it. | #71 |
