

「[Fable 5.2] Small [[cli]] for getting [Live Activities](Live%20Activities.md) to start, be fed, and stopped.」
「[Fable 5.2] Designed for use by agents.」

「[Fable 5.2] An active activity can serve as a form of communication between an afk human and an agent.」

「[Fable 5.2] the activity name will be derived from the Agent name」

```
# 「[Fable 5.2] starts without arguments,」
# 「[Fable 5.2] only one activity at a time per agent session」
「[Fable 5.2] activity start」

# 「[Fable 5.2] can only start if an activity already started」
「[Fable 5.2] activity feed '{"text": "building"}'」

# 「[Fable 5.2] A Y/N approval,」
# 「[Fable 5.2] can only be invoked if `activity feed` fed it.」
# 「[Fable 5.2] it ends the activity when answered.」
「[Fable 5.2] activity approval」
「[Fable 5.2] {"approved": true}」

# 「[Fable 5.2] stop current activity」
「[Fable 5.2] activity end」

```
