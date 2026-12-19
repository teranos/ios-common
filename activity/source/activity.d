// "Small cli for getting Live Activities to start, be fed, and stopped."
// "Designed for use by agents."
// "An active activity can serve as a form of communication between an afk human and an agent."
//
// 「[Opus 5.5] Every command is one signed request to remote-notification-service (ios-common's」
// 「[Opus 5.5] remote-notification-service/), signed by ~/.qntx/key as dq signs. What the service」
// 「[Opus 5.5] answers is printed as it answered; what it refused is printed as it refused, exit 1.」
module activity;

import core.time : seconds;
import std.json;
import std.process : environment;
import std.stdio : stderr, stdout, writeln;

/// 「[Opus 5.5] Where the service is, and the phone it reaches.」
enum serviceDefault = "https://gslfpfzwf4dls5ske3sdxu5i4m0wpmnf.lambda-url.eu-central-1.on.aws/";
enum phoneDefault = "operator";

/// 「[Opus 5.5] The caller cant go longer than 25 minutes.」
enum lastsSeconds = 25 * 60;

enum catalog = "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json";

/// 「[Opus 5.5] What the activity stands as between commands, beside the session's name.」
struct Standing
{
    long due;
    string text;
    /// 「[Opus 5.5] When the last thing was put on it, in unix milliseconds.」
    long put;
    /// 「[Opus 5.5] A feed was displayed since the last approval.」
    bool fed;
    /// 「[Opus 5.5] An approval was answered and no feed came since: the next feed goes at once.」
    bool answered;
    /// 「[Opus 5.5] An approval is asked: nothing is fed over it.」
    bool asking;
    /// 「[Opus 5.5] The feed waiting for its turn, by the name it gave itself: empty where none waits.」
    string queued;
}

// "you need to give it at least 6 seconds, before you decide to start the 1st feed"
// "and another 6 sec before you put something else on it,"
enum between = 6000;

/// 「[Opus 5.5] When the next thing may be put on it, in unix milliseconds.」
// "feed after approval is allowed to happen immediately after. and continues with 6s cadence"
long slotOf(Standing s)
{
    return s.answered ? 0 : s.put + between;
}

/// 「[Opus 5.5] Now, in unix milliseconds.」
long nowMs()
{
    import std.datetime.systime : Clock, SysTime;

    return (Clock.currTime - SysTime.fromUnixTime(0)).total!"msecs";
}

/// 「[Opus 5.5] Whether word is what a start is given, and why not.」
// "one single word, less than 8 characters,"
bool wordFits(string word, out string why)
{
    import std.algorithm.searching : any;
    import std.uni : isWhite;
    import std.utf : count;

    if (word.length == 0)
        return fail(why, "activity start takes one word, which the island shows in its smallest state");
    if (word.any!isWhite)
        return fail(why, "activity start takes one single word, and " ~ word ~ " is more");
    if (count(word) >= 8)
        return fail(why, "activity start takes a word of less than 8 characters, and " ~ word ~ " is longer");
    return true;
}

/// 「[Opus 5.5] The command line, as main is given it.」
int run(string[] args)
{
    if (args.length < 2)
        return usage();
    string name, why;
    const session = environment.get("CLAUDE_CODE_SESSION_ID", "");
    if (!sessionName(environment.get("HOME", ""), session, name, why))
        return refused(why);
    switch (args[1])
    {
    case "start":
        return args.length < 3 ? refused("activity start takes one word, less than 8 characters") : start(session,
                name, args[2]);
    case "feed":
        return args.length < 3 ? refused("activity feed takes what it is fed, as {\"text\": ...}") : feed(session,
                name, args[2]);
    case "approval":
        return approval(session, name);
    case "end":
        return end(session, name);
    default:
        return usage();
    }
}

int usage()
{
    stderr.writeln("activity start <word> | activity feed '{\"text\": \"...\"}' | activity approval | activity end");
    return 2;
}

/// 「[Opus 5.5] An error is printed whole, where it is met, and the command fails.」
int refused(string why)
{
    JSONValue said = ["why": why];
    stderr.writeln(said.toString);
    return 1;
}

// "the activity name will be derived from the Agent name"
/// 「[Opus 5.5] The name the session was given, as ground keeps it: the first line of」
/// 「[Opus 5.5] ~/.qntx/sessions/<session>/name (Ground-Code source/naming.d).」
bool sessionName(string home, string session, out string name, out string why)
{
    import std.algorithm : all;
    import std.ascii : isAlphaNum;
    import std.file : exists, readText;
    import std.path : buildPath;
    import std.string : lineSplitter, strip;

    if (session.length == 0)
        return fail(why, "CLAUDE_CODE_SESSION_ID is not set, so this is no agent session's");
    if (!session.all!(c => isAlphaNum(c) || c == '-' || c == '_'))
        return fail(why, "CLAUDE_CODE_SESSION_ID " ~ session ~ " is no session's id");
    const at = buildPath(home, ".qntx", "sessions", session, "name");
    if (!exists(at))
        return fail(why, at ~ " is not there: the session has no name yet, and ground name gives it one");
    foreach (line; readText(at).lineSplitter)
    {
        name = line.strip;
        break;
    }
    if (name.length == 0)
        return fail(why, at ~ " names nobody");
    if (!name.all!(c => isAlphaNum(c) || c == '-' || c == '_' || c == '.'))
        return fail(why, at ~ " names " ~ name ~ ", which is no activity's name");
    return true;
}

bool fail(out string why, string said)
{
    why = said;
    return false;
}

string standingAt(string session)
{
    import std.path : buildPath;

    return buildPath(environment.get("HOME", ""), ".qntx", "sessions", session, "activity");
}

bool readStanding(string session, out Standing s)
{
    import std.file : exists, readText;

    const at = standingAt(session);
    if (!exists(at))
        return false;
    auto j = parseJSON(readText(at));
    s.due = j["due"].integer;
    s.text = j["text"].str;
    s.put = "put" in j ? j["put"].integer : 0;
    s.fed = "fed" in j ? j["fed"].boolean : s.text.length > 0;
    s.answered = "answered" in j && j["answered"].boolean;
    s.asking = "asking" in j && j["asking"].boolean;
    s.queued = "queued" in j ? j["queued"].str : "";
    return true;
}

void keepStanding(string session, Standing s)
{
    import std.file : write;

    JSONValue j = ["text": s.text, "queued": s.queued];
    j["due"] = s.due;
    j["put"] = s.put;
    j["fed"] = s.fed;
    j["answered"] = s.answered;
    j["asking"] = s.asking;
    write(standingAt(session), j.toString);
}

/// 「[Opus 5.5] The activity's file, held by one command at a time while it is read and written, until the」
/// 「[Opus 5.5] File returned is let go of.」
auto held(string session)
{
    import std.stdio : File;

    auto f = File(standingAt(session) ~ ".lock", "w");
    f.lock();
    return f;
}

void dropStanding(string session)
{
    import std.file : exists, remove;

    const at = standingAt(session);
    if (exists(at))
        remove(at);
}

// "oh, right, name of agent does go in 1B"
/// 「[Opus 5.5] The island's A2UI surface. What the island draws of it (island/widget/IslandWidget.swift, Read)」
/// 「[Opus 5.5] is the Pill's title and the lead Approval's says: the Pill's title is what it was fed, the」
/// 「[Opus 5.5] agent's name until then, and slot 1b the agent's name. Asking, the Approval holds yes and no.」
JSONValue surface(string name, string text, long due, bool asking)
{
    JSONValue options = JSONValue(JSONValue[].init);
    if (asking)
    {
        // 「[Opus 5.5] Pressed, it stands (island/shared/Shown.swift, Leaves): the agent goes on feeding it.」
        options.array ~= parseJSON(`{"label":"yes","means":"yes","steps":[{"says":"Approved","settles":"stands"}]}`);
        options.array ~= parseJSON(`{"label":"no","means":"no","steps":[{"says":"Denied","settles":"stands"}]}`);
    }
    JSONValue approval = parseJSON(`{"id":"waits","component":"Approval","checks":[],"value":{"@path":"/stands"}}`);
    approval["title"] = text.length ? text : name;
    approval["says"] = asking ? name ~ " asks" : "";
    approval["options"] = options;
    approval["action"] = parseJSON(`{"event":{"name":"decided","context":{"stands":{"@path":"/stands"}}}}`);
    approval["action"]["event"]["context"]["waits"] = "activity/" ~ name;

    JSONValue create = parseJSON(`{"components":[{"id":"root","component":"Pill","child":"waits","title":{"@path":"/title"}}]}`);
    create["surfaceId"] = "activity/" ~ name;
    create["catalogId"] = catalog;
    create["components"].array ~= approval;
    JSONValue data = ["title": text.length ? text : name];
    create["dataModel"] = data;
    JSONValue metadata = ["due": due];
    create["metadata"] = metadata;

    JSONValue message = ["version": "1.0"];
    message["createSurface"] = create;
    JSONValue state = ["a2ui": [message]];
    state["head"] = [name];
    return state;
}

// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
// "which is what you start it with."
int start(string session, string name, string word)
{
    import std.datetime.systime : Clock;

    string why;
    if (!wordFits(word, why))
        return refused(why);
    Standing was;
    // "only one activity at a time per agent session"
    // 「[Opus 5.5] One past its time is gone: the service ends it, and a start ends it first where it has not yet.」
    if (readStanding(session, was) && Clock.currTime.toUnixTime < was.due)
        return refused(name ~ " has an activity started already; activity end stops it");
    Standing s = Standing(Clock.currTime.toUnixTime + lastsSeconds, "");
    JSONValue asked = ask(name, "start");
    asked["phone"] = environment.get("ACTIVITY_PHONE", phoneDefault);
    asked["type"] = "WaitsAttributes";
    JSONValue attributes = ["waits": "activity/" ~ name, "kind": "activity", "title": "", "word": word];
    asked["attributes"] = attributes;
    asked["state"] = surface(name, s.text, s.due, false);
    asked["title"] = name;
    asked["body"] = name ~ " started";
    asked["stale"] = s.due;
    JSONValue said;
    if (const failed = send(asked, said))
        return failed;
    s.put = nowMs();
    keepStanding(session, s);
    writeln(said.toString);
    return 0;
}

// "can only start if an activity already started"
// "and a feed has a queue of 1"
/// 「[Opus 5.5] A feed waits for its slot. While it waits it is the one queued; a newer feed takes its place, and」
/// 「[Opus 5.5] it is not put on at all, which it says.」
int feed(string session, string name, string fed)
{
    import core.thread : Thread;
    import std.random : uniform;

    Standing s;
    if (!readStanding(session, s))
        return refused(name ~ " has no activity started; activity start starts one");
    JSONValue j;
    try
        j = parseJSON(fed);
    catch (JSONException e)
        return refused("activity feed takes JSON, as {\"text\": ...}, and this is none: " ~ e.msg);
    if (j.type != JSONType.object || "text" !in j || j["text"].type != JSONType.string || j["text"].str.length == 0)
        return refused("activity feed takes {\"text\": ...}, with text");
    const text = j["text"].str;
    const mine = to!string(uniform!ulong(), 16);
    for (bool first = true;; first = false)
    {
        long wait;
        {
            auto hold = held(session);
            if (!readStanding(session, s))
                return refused(name ~ " has no activity started; activity start starts one");
            if (s.asking)
                return refused(name ~ " is asked to approve; a feed follows its answer");
            if (!first && s.queued != mine)
                return refused("a newer feed took this one's place, so it was not put on: a feed has a queue of 1");
            const at = nowMs();
            if (at >= slotOf(s))
            {
                s.put = at;
                s.queued = "";
                s.answered = false;
                keepStanding(session, s);
                break;
            }
            s.queued = mine;
            keepStanding(session, s);
            wait = slotOf(s) - at;
        }
        Thread.sleep(wait.msecs);
    }
    s.text = text;
    JSONValue asked = ask(name, "update");
    asked["state"] = surface(name, s.text, s.due, false);
    asked["stale"] = s.due;
    asked["priority"] = 5;
    JSONValue said;
    int status;
    if (const failed = send(asked, said, status))
    {
        // 「[Opus 5.5] Over at the service, or never started there: let go of here, as the service said.」
        if (status == 404 || status == 409)
            dropStanding(session);
        return failed;
    }
    {
        // 「[Opus 5.5] What is next counts its 6 seconds from when this was displayed: when the service answered.」
        auto hold = held(session);
        if (readStanding(session, s))
        {
            s.text = text;
            s.fed = true;
            s.put = nowMs();
            keepStanding(session, s);
        }
    }
    writeln(said.toString);
    return 0;
}

// "A Y/N approval,"
// "can only be invoked if `activity feed` fed it."
// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
// "same rule for approval, but for an approval a feed needs to have been displayed first."
int approval(string session, string name)
{
    const done = asks(session, name);
    auto hold = held(session);
    Standing s;
    if (readStanding(session, s) && s.asking)
    {
        s.asking = false;
        keepStanding(session, s);
    }
    return done;
}

int asks(string session, string name)
{
    import core.thread : Thread;
    import std.algorithm.comparison : min;
    import std.datetime.systime : Clock;

    Standing s;
    if (!readStanding(session, s))
        return refused(name ~ " has no activity started; activity start starts one");
    if (!s.fed && s.queued.length == 0)
        return refused(name ~ "'s activity shows no feed since it was last asked; activity feed says what is approved");
    // 「[Opus 5.5] last is when this run is over, ending included: its time, or, past it already, the ending alone.」
    // 「[Opus 5.5] No sleep, request or retry of it waits past last; asking stops early enough to end by then.」
    const began = Clock.currTime.toUnixTime;
    const last = s.due > began ? s.due : began + ending;
    const asking = last - ending;
    JSONValue said;
    int status;
    // 「[Opus 5.5] Left asked by a run before this, which did not live to read its press: a press kept is that answer.」
    // 「[Opus 5.5] Never otherwise: what is kept then answers the proposal before, read already.」
    if (s.asking)
    {
        if (const failed = send(ask(name, "answer"), said, status, min(last - endsIn, began + step)))
        {
            if (Clock.currTime.toUnixTime >= asking)
                return expired(session, name, s, last);
            return failed;
        }
        if ("answer" in said)
            return answered(session, said);
    }
    // 「[Opus 5.5] Past its time nothing is asked: it is gone, and the agent decides.」
    if (Clock.currTime.toUnixTime >= asking)
        return expired(session, name, s, last);
    // 「[Opus 5.5] A feed queued is displayed first, and what is asked is asked of it, in its slot.」
    while (true)
    {
        long wait;
        {
            auto hold = held(session);
            if (!readStanding(session, s))
                return refused(name ~ " has no activity started; activity start starts one");
            const at = nowMs();
            if (s.queued.length)
                wait = 200;
            else if (!s.fed)
                return refused(name ~ "'s feed was not displayed, so nothing is asked of it");
            else if (at >= slotOf(s))
            {
                s.put = at;
                s.fed = false;
                s.answered = false;
                s.asking = true;
                keepStanding(session, s);
                break;
            }
            else
                wait = slotOf(s) - at;
        }
        const left = (asking - Clock.currTime.toUnixTime) * 1000;
        if (left <= 0)
            return expired(session, name, s, last);
        Thread.sleep(min(wait, left).msecs);
    }
    JSONValue asked = ask(name, "update");
    asked["asks"] = true;
    asked["state"] = surface(name, s.text, s.due, true);
    asked["stale"] = s.due;
    asked["title"] = name ~ " asks";
    asked["body"] = s.text;
    const sent = send(asked, said, status, asking);
    {
        // 「[Opus 5.5] What is next counts its 6 seconds from when this was displayed: when the service answered.」
        auto hold = held(session);
        Standing now;
        if (readStanding(session, now))
        {
            now.put = nowMs();
            keepStanding(session, now);
        }
    }
    if (const failed = sent)
    {
        // 「[Opus 5.5] Over: answered on the phone meanwhile is the answer; over otherwise is what the service said.」
        if (status == 409)
            return over(session, name, failed, last);
        if (Clock.currTime.toUnixTime >= asking)
            return expired(session, name, s, last);
        return failed;
    }
    // 「[Opus 5.5] Asked until it is answered, or its time ran out: then nothing was pressed, and the」
    // 「[Opus 5.5] agent decides, as with a question nobody answered.」
    for (long left = asking - Clock.currTime.toUnixTime; left > 0; left = asking - Clock.currTime.toUnixTime)
    {
        Thread.sleep(min(left, 3).seconds);
        if (Clock.currTime.toUnixTime >= asking)
            break;
        if (const failed = send(ask(name, "answer"), said, status, asking))
        {
            if (Clock.currTime.toUnixTime >= asking)
                break;
            return failed;
        }
        if ("answer" in said)
            return answered(session, said);
    }
    return expired(session, name, s, last);
}

/// 「[Opus 5.5] The seconds kept at the end of an approval's time for ending it; what a read of its answer may」
/// 「[Opus 5.5] take; and what is kept, past every read, for the end itself.」
enum ending = 10;
enum step = 5;
enum endsIn = 5;

// "When the time expires, it's gone"
/// 「[Opus 5.5] Its time ran out unanswered: it is ended, off the Lock Screen at once, and nothing was approved.」
/// 「[Opus 5.5] All of it by last.」
int expired(string session, string name, Standing s, long last)
{
    import std.algorithm.comparison : min;
    import std.datetime.systime : Clock;

    JSONValue said;
    int status;
    // 「[Opus 5.5] A read that ran out of its time never keeps the end from being sent: an end the service takes」
    // 「[Opus 5.5] says no press was kept, and one it holds over is read after.」
    if (send(ask(name, "answer"), said, status, min(last - endsIn, Clock.currTime.toUnixTime + step)) == 0 && "answer" in said)
        return answered(session, said);
    JSONValue end = ask(name, "end");
    end["state"] = surface(name, s.text, s.due, false);
    end["dismissal"] = Clock.currTime.toUnixTime;
    if (const failed = send(end, said, status, last))
    {
        if (status == 409)
            return over(session, name, failed, last);
        if (status == 404)
            dropStanding(session);
        return failed;
    }
    dropStanding(session);
    writeln(`{"approved":null}`);
    return 0;
}

/// 「[Opus 5.5] The service holds it over: a press kept meanwhile is the answer. Let go of here only once」
/// 「[Opus 5.5] the service said there is none; unread, it is kept, so asking again reads it. By last.」
int over(string session, string name, int failed, long last)
{
    JSONValue said;
    int status;
    if (const unread = send(ask(name, "answer"), said, status, last))
        return unread;
    if ("answer" in said)
        return answered(session, said);
    dropStanding(session);
    return failed;
}

/// 「[Opus 5.5] The press is the answer, printed. The activity goes on until the service closes it, fed meanwhile.」
int answered(string session, JSONValue said)
{
    Standing s;
    auto hold = held(session);
    if (readStanding(session, s) && "closes" in said && said["closes"].type == JSONType.integer)
    {
        s.due = said["closes"].integer;
        s.asking = false;
        s.answered = true;
        keepStanding(session, s);
    }
    else
        dropStanding(session);
    hold.unlock();
    JSONValue approved = ["approved": pressedYes(said["answer"])];
    writeln(approved.toString);
    return 0;
}

/// 「[Opus 5.5] Whether the press was yes: the option written at /stands, as the island writes it.」
bool pressedYes(JSONValue answer)
{
    if (answer.type != JSONType.object)
        return false;
    auto action = "action" in answer;
    if (action is null || action.type != JSONType.object)
        return false;
    auto context = "context" in *action;
    if (context is null || context.type != JSONType.object)
        return false;
    auto stands = "stands" in *context;
    if (stands is null || stands.type != JSONType.object)
        return false;
    auto option = "option" in *stands;
    return option !is null && option.type == JSONType.string && option.str == "yes";
}

// "stop current activity"
/// 「[Opus 5.5] Ends what the service holds as this agent's activity, also when nothing of it was kept here: a」
/// 「[Opus 5.5] start whose answer was lost on the way back is ended too. What the service holds as over, or」
/// 「[Opus 5.5] never started, is let go of here, and what it said is printed.」
int end(string session, string name)
{
    import std.datetime.systime : Clock;

    Standing s;
    if (!readStanding(session, s))
        s = Standing(Clock.currTime.toUnixTime, "");
    JSONValue asked = ask(name, "end");
    asked["state"] = surface(name, s.text, s.due, false);
    JSONValue said;
    int status;
    if (const failed = send(asked, said, status))
    {
        if (status == 404 || status == 409)
            dropStanding(session);
        return failed;
    }
    dropStanding(session);
    writeln(said.toString);
    return 0;
}

JSONValue ask(string name, string event)
{
    JSONValue asked = ["activity": name, "event": event];
    return asked;
}

/// 「[Opus 5.5] One request to the service, signed for it alone. 0 when it answered 200, with what it」
/// 「[Opus 5.5] answered in said; otherwise 1, what it answered printed as it answered.」
int send(JSONValue asked, out JSONValue said)
{
    int status;
    return send(asked, said, status);
}

/// 「[Opus 5.5] send, with the status the service answered; 0 where it was not reached.」
int send(JSONValue asked, out JSONValue said, out int status)
{
    return send(asked, said, status, 0);
}

/// 「[Opus 5.5] send, waiting and asking again no later than until, in unix seconds; 0 is no such bound.」
int send(JSONValue asked, out JSONValue said, out int status, long until)
{
    import std.algorithm.searching : startsWith;

    const url = environment.get("ACTIVITY_SERVICE", serviceDefault);
    // 「[Opus 5.5] What is signed and what was fed never cross the wire in the clear.」
    if (!url.startsWith("https://"))
        return refused("ACTIVITY_SERVICE is " ~ url ~ ", and activity speaks to the service over https alone");
    char[4096] path;
    Key key;
    SacredError why;
    scope (exit)
        why.release();
    if (!defaultKeyPath(path[], why) || !readKey(path.ptr, key, why))
        return refused(why.made ? why.title.idup ~ ": " ~ why.why.idup : "the key was not read, and there was no memory to say why");

    // 「[Opus 5.5] Too early is the phone not having said the activity's own token yet: asked again, a」
    // 「[Opus 5.5] minute at most, each time signed anew.」
    import core.thread : Thread;
    import std.datetime.systime : Clock;

    const now = Clock.currTime.toUnixTime;
    if (until > 0 && left(until) <= Duration.zero)
        return refused("its time ran out before the service was asked: " ~ asked["event"].str);
    const last = until > 0 && until < now + 60 ? until : now + 60;
    while (true)
    {
        char[] answered;
        if (const failed = sendOnce(url, key, asked, status, answered, why, until))
            return failed;
        if (status == 425 && Clock.currTime.toUnixTime + 2 < last)
        {
            Thread.sleep(2.seconds);
            continue;
        }
        if (status != 200)
        {
            stderr.writeln(answered.length ? answered.idup : `{"why":"the service answered ` ~ status.to!string ~ `"}`);
            return 1;
        }
        try
            said = parseJSON(answered.length ? answered : "{}");
        catch (JSONException e)
            return refused("the service answered no JSON: " ~ answered.idup);
        return 0;
    }
}

/// 「[Opus 5.5] What is left until until, in unix seconds, to the hnsec.」
Duration left(long until)
{
    import std.datetime.systime : Clock, SysTime;

    return SysTime.fromUnixTime(until) - Clock.currTime;
}

int sendOnce(string url, ref const Key key, JSONValue asked, out int status, out char[] answered, ref SacredError why, long until)
{
    import std.algorithm.comparison : clamp;
    import std.datetime.systime : Clock;

    import dq.sign : authorization;
    import std.net.curl : HTTP, CurlException;

    char[2048] buf;
    char[] value;
    if (!authorization(buf[], url, "activity", key, value, why))
        return refused(why.made ? why.title.idup ~ ": " ~ why.why.idup : "it was not signed, and there was no memory to say why");

    auto http = HTTP(url);
    http.method = HTTP.Method.post;
    http.addRequestHeader("authorization", value.idup);
    http.addRequestHeader("content-type", "application/json");
    // 「[Opus 5.5] What is left of until to the millisecond, less what curl was measured running past its own」
    // 「[Opus 5.5] timeout against a service that never answered (34 to 125ms): none left is no request.」
    const remains = until > 0 ? left(until) - 250.msecs : 20.seconds;
    if (remains < 1.msecs)
        return refused("its time ran out before the service was asked: " ~ asked["event"].str);
    http.operationTimeout = remains < 20.seconds ? remains : 20.seconds;
    // 「[Opus 5.5] Never sent on: a redirect, to http:// above all, is answered as its status. In Phobos uint.max」
    // 「[Opus 5.5] sets curl's followlocation to 0 (std/net/curl.d, maxRedirects).」
    http.maxRedirects = uint.max;
    http.postData = asked.toString;
    char[] got;
    http.onReceive = (ubyte[] data) { got ~= cast(char[]) data; return data.length; };
    try
        http.perform();
    catch (CurlException e)
        return refused("the service was not reached: " ~ e.msg);
    status = http.statusLine.code;
    answered = got;
    return 0;
}

import std.conv : to;
import core.time : Duration, msecs, seconds;

unittest
{
    string why;
    assert(wordFits("build", why));
    assert(wordFits("ünïcod", why), "characters, not bytes");
    assert(!wordFits("", why));
    assert(!wordFits("two words", why) && why == "activity start takes one single word, and two words is more");
    assert(!wordFits("eightchr", why), "8 is not less than 8");
    assert(wordFits("sevench", why));
}

unittest
{
    assert(slotOf(Standing(0, "", 1000)) == 7000, "6 seconds after what was put");
    assert(slotOf(Standing(0, "", 1000, true, true)) == 0, "a feed after an answer goes at once");
}
import dq.sign : defaultKeyPath, Key, readKey;
import sacred_error : SacredError;

unittest
{
    auto s = surface("Perf", "building", 100, false);
    auto create = s["a2ui"][0]["createSurface"];
    assert(create["surfaceId"].str == "activity/Perf");
    assert(create["metadata"]["due"].integer == 100);
    assert(create["components"][1]["title"].str == "building");
    assert(create["components"][1]["options"].array.length == 0);
    assert(create["dataModel"]["title"].str == "building", "what it was fed is the Pill's title, which is drawn");
    assert(s["head"][0].str == "Perf", "the agent's name is slot 1b");
    assert(create["components"][1]["says"].str == "");
    auto asking = surface("Perf", "merge it?", 100, true)["a2ui"][0]["createSurface"]["components"][1];
    assert(asking["options"].array.length == 2 && asking["options"][0]["means"].str == "yes");
    assert(asking["says"].str == "Perf asks");
    assert(surface("Perf", "", 100, false)["a2ui"][0]["createSurface"]["dataModel"]["title"].str == "Perf");
}

unittest
{
    assert(pressedYes(parseJSON(`{"version":"1.0","action":{"context":{"stands":{"option":"yes","says":"Approved"}}}}`)));
    assert(!pressedYes(parseJSON(`{"version":"1.0","action":{"context":{"stands":{"option":"no"}}}}`)));
    assert(!pressedYes(parseJSON(`{"version":"1.0","action":{"context":{"stands":null}}}`)));
    assert(!pressedYes(parseJSON(`{}`)));
    assert(!pressedYes(parseJSON(`"yes"`)), "an answer that is no object");
    assert(!pressedYes(parseJSON(`{"action":"yes"}`)), "an action that is no object");
    assert(!pressedYes(parseJSON(`{"action":{"context":[1]}}`)), "a context that is no object");
}

unittest
{
    import std.file : mkdirRecurse, rmdirRecurse, tempDir, write;
    import std.path : buildPath;

    const home = buildPath(tempDir, "activity-name");
    mkdirRecurse(buildPath(home, ".qntx", "sessions", "ses-1"));
    scope (exit)
        rmdirRecurse(home);
    write(buildPath(home, ".qntx", "sessions", "ses-1", "name"), "Perf\nhttps://laye.ground.institute\nuser\n");
    string name, why;
    assert(sessionName(home, "ses-1", name, why) && name == "Perf");
    assert(!sessionName(home, "ses-2", name, why), "a session with no name");
    assert(!sessionName(home, "", name, why), "no session");
    assert(!sessionName(home, "..", name, why), "two dots are no session's id");
}
