

Small [[cli]] for getting [Live Activities](Live%20Activities.md) to start, be fed, and stopped.
Designed for use by agents. 

An active activity can serve as a form of communication between an afk human and an agent.

the activity name will be derived from the Agent name

```
# starts without arguments, 
# only one activity at a time per agent session
activity start

# can only start if an activity already started
activity feed '{"text": "building"}'

# A Y/N approval, 
# can only be invoked if `activity feed` fed it. 
# it ends the activity when answered.
activity approval 
{"approved": true}

# stop current activity
activity end

```
