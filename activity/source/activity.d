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

/// 「[Opus 5.5] What the activity stands as between commands, beside the session's name. The service owns」
/// 「[Opus 5.5] its rules: the word, the 6 seconds, the queue of 1, and what an approval asks of.」
// "but in reality the service should own this"
struct Standing
{
    long due;
    string text;
    /// 「[Opus 5.5] An approval is asked: a run that did not live to read its press left it so.」
    bool asking;
    /// 「[Opus 5.5] The name of the feed displayed, which text is: an approval asks of it.」
    string feed;
    /// 「[Opus 5.5] The name of the proposal asked: an answer is read as its answer only where it says it.」
    string proposal;
    long put;
    /// 「[Opus 5.5] The start the service named: an answer read is of this activity only where it names it.」
    string start;
}

/// 「[Opus 5.5] A new name, for a feed or a proposal: 16 hex characters of chance.」
string named()
{
    import std.format : format;
    import std.random : uniform;

    return format("%016x", uniform!ulong());
}

/// 「[Opus 5.5] The command line, as main is given it.」
int run(string[] args)
{
    if (args.length < 2)
        return usage();
    string name, why;
    const session = environment.get("CLAUDE_CODE_SESSION_ID", "");
    if (!sessionName(environment.get("HOME", ""), session, name, why))
        return refused("session", "this session has no activity", why);
    switch (args[1])
    {
    case "start":
        return args.length < 3 ? refused("start", "nothing was started", "activity start takes one word, less than 8 characters") : start(session,
                name, args[2]);
    case "feed":
        return args.length < 3 ? refused("feed", "nothing was fed", "activity feed takes what it is fed, as {\"text\": ...}") : feed(session,
                name, args[2]);
    case "approval":
        return approval(session, name);
    case "end":
        return end(session, name);
    case "trust":
        return trust();
    default:
        return usage();
    }
}

int usage()
{
    refused("usage", "nothing was done", "activity start <word> | activity feed '{\"text\": \"...\"}' | activity approval | activity end | activity trust");
    return 2;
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
    import std.file : exists, readText, FileException;

    const at = standingAt(session);
    if (!exists(at))
        return false;
    string text;
    // 「[Opus 5.5] Let go of between the look and the read: none. Any other failure to read it is said, as it is.」
    try
        text = readText(at);
    catch (FileException e)
    {
        if (exists(at))
            throw e;
        return false;
    }
    auto j = parseJSON(text);
    s.due = j["due"].integer;
    s.text = j["text"].str;
    s.asking = "asking" in j && j["asking"].boolean;
    s.feed = "feed" in j ? j["feed"].str : "";
    s.proposal = "proposal" in j ? j["proposal"].str : "";
    s.put = "put" in j && j["put"].type == JSONType.integer ? j["put"].integer : 0;
    s.start = "start" in j && j["start"].type == JSONType.string ? j["start"].str : "";
    return true;
}

void keepStanding(string session, Standing s)
{
    import std.file : rename, write;

    JSONValue j = ["text": s.text, "feed": s.feed, "proposal": s.proposal, "start": s.start];
    j["due"] = s.due;
    j["asking"] = s.asking;
    j["put"] = s.put;
    // 「[Opus 5.5] Written whole beside it, then put in its place: a read never finds it half written.」
    const at = standingAt(session);
    write(at ~ ".new", j.toString);
    rename(at ~ ".new", at);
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
JSONValue surface(string name, string text, long due, bool asking, string proposal = "")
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
    // 「[Opus 5.5] Said back with the press, as it is (island/shared/Shown.swift, action): the service takes the」
    // 「[Opus 5.5] press for this proposal alone.」
    if (asking)
        approval["action"]["event"]["context"]["proposal"] = proposal;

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

    Standing was;
    // "only one activity at a time per agent session"
    // 「[Opus 5.5] One past its time is gone: the service ends it, and a start ends it first where it has not yet.」
    if (readStanding(session, was) && Clock.currTime.toUnixTime < was.due)
        return refused("start", "nothing was started", name ~ " has an activity started already; activity end stops it");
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
    // "When the time expires, it's gone"
    asked["ends"] = s.due;
    JSONValue said;
    if (const failed = send(asked, said))
        return failed;
    if (said.type == JSONType.object && "start" in said && said["start"].type == JSONType.string)
        s.start = said["start"].str;
    keepStanding(session, s);
    writeln(said.toString);
    return 0;
}

// "can only start if an activity already started"
/// 「[Opus 5.5] The service puts it on in its slot, or answers why not. Displayed, its text and name are kept here:」
/// 「[Opus 5.5] an approval shows that text, and asks of the feed by that name.」
int feed(string session, string name, string fed)
{
    Standing s;
    if (!readStanding(session, s))
        return refused("feed", "nothing was fed", name ~ " has no activity started; activity start starts one");
    JSONValue j;
    try
        j = parseJSON(fed);
    catch (JSONException e)
        return refused("feed", "nothing was fed", "activity feed takes JSON, as {\"text\": ...}, and this is none: " ~ e.msg);
    if (j.type != JSONType.object || "text" !in j || j["text"].type != JSONType.string || j["text"].str.length == 0)
        return refused("feed", "nothing was fed", "activity feed takes {\"text\": ...}, with text");
    const text = j["text"].str;
    const mine = named();
    JSONValue asked = ask(name, "update");
    asked["state"] = surface(name, text, s.due, false);
    asked["stale"] = s.due;
    asked["priority"] = 5;
    asked["feed"] = mine;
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
        auto hold = held(session);
        // 「[Opus 5.5] Kept only over what was displayed before it: a feed answered late never stands over a newer one.」
        const put = said.type == JSONType.object && "put" in said && said["put"].type == JSONType.integer ? said["put"].integer : 0;
        if (readStanding(session, s) && put > s.put)
        {
            s.text = text;
            s.feed = mine;
            s.put = put;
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
    import core.thread : Thread;
    import std.algorithm.comparison : min;
    import std.datetime.systime : Clock;

    Standing s;
    if (!readStanding(session, s))
        return refused("approval", "no approval was asked", name ~ " has no activity started; activity start starts one");
    // 「[Opus 5.5] last is when this run is over, ending included: its time, or, past it already, the ending alone.」
    // 「[Opus 5.5] No sleep, request or retry of it waits past last; asking stops early enough to end by then.」
    const began = Clock.currTime.toUnixTime;
    const last = s.due > began ? s.due : began + ending;
    const asking = last - ending;
    JSONValue said;
    int status;
    // 「[Opus 5.5] Left asked by a run before this, which did not live to read its press: its answer, where the service」
    // 「[Opus 5.5] keeps one to that proposal, is the answer. Otherwise it is asked again by the same name.」
    if (s.asking && s.proposal.length)
    {
        if (const failed = send(ask(name, "answer"), said, status, min(last - endsIn, began + step)))
        {
            if (reached(asking))
                return expired(session, name, s, last);
            return failed;
        }
        if (answersTo(said, s.proposal))
            return answered(session, said, s.proposal);
    }
    // 「[Opus 5.5] Past its time nothing is asked: it is gone, and the agent decides.」
    if (reached(asking))
        return expired(session, name, s, last);
    {
        // 「[Opus 5.5] Kept before it is sent: a run cut off after can tell its answer from any other.」
        auto hold = held(session);
        if (!readStanding(session, s))
            return refused("approval", "no approval was asked", name ~ " has no activity started; activity start starts one");
        // "for an approval a feed needs to have been displayed first."
        if (!s.feed.length)
            return refused("approval", "no approval was asked", name ~ " shows no feed displayed yet; a feed says what is approved, first");
        if (!s.asking || !s.proposal.length)
            s.proposal = named();
        s.asking = true;
        keepStanding(session, s);
    }
    JSONValue asked = ask(name, "update");
    asked["asks"] = true;
    asked["proposal"] = s.proposal;
    asked["of"] = s.feed;
    asked["state"] = surface(name, s.text, s.due, true, s.proposal);
    asked["stale"] = s.due;
    asked["title"] = name ~ " asks";
    asked["body"] = s.text;
    // 「[Opus 5.5] The service asks it in its slot, of the feed displayed, after a feed it holds queued is.」
    if (const failed = send(asked, said, status, asking))
    {
        // 「[Opus 5.5] Over: answered on the phone meanwhile is the answer; over otherwise is what the service said.」
        if (status == 409 && !(said.type == JSONType.object && "shown" in said))
            return over(session, name, s, failed, last);
        // 「[Opus 5.5] Refused, it was not asked: nothing of it stands. Not reached, or failing there, it may」
        // 「[Opus 5.5] have been: it stays asked, and is read and asked again by its name.」
        if (status >= 400 && status < 500)
            unasked(session, s.proposal);
        if (reached(asking))
            return expired(session, name, s, last);
        return failed;
    }
    // 「[Opus 5.5] Asked until it is answered, or its time ran out: then nothing was pressed, and the」
    // 「[Opus 5.5] agent decides, as with a question nobody answered.」
    while (!reached(asking))
    {
        Thread.sleep(min(left(asking) - 1.seconds, 3.seconds));
        if (reached(asking))
            break;
        if (const failed = send(ask(name, "answer"), said, status, asking))
        {
            if (reached(asking))
                break;
            return failed;
        }
        if (answersTo(said, s.proposal))
            return answered(session, said, s.proposal);
    }
    return expired(session, name, s, last);
}

/// 「[Opus 5.5] Whether what the service said is an answer to proposal.」
bool answersTo(JSONValue said, string proposal)
{
    return said.type == JSONType.object && "answer" in said && "proposal" in said
        && said["proposal"].type == JSONType.string && said["proposal"].str == proposal;
}

/// 「[Opus 5.5] Nothing is asked: what was kept of the proposal is let go of, while it is still that proposal.」
void unasked(string session, string proposal)
{
    auto hold = held(session);
    Standing s;
    if (readStanding(session, s) && s.proposal == proposal)
    {
        s.asking = false;
        s.proposal = "";
        keepStanding(session, s);
    }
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
    if (s.asking && s.proposal.length && send(ask(name, "answer"), said, status, min(last - endsIn, Clock.currTime.toUnixTime + step)) == 0
            && answersTo(said, s.proposal))
        return answered(session, said, s.proposal);
    JSONValue end = ask(name, "end");
    end["state"] = surface(name, s.text, s.due, false);
    end["dismissal"] = Clock.currTime.toUnixTime;
    // 「[Opus 5.5] Ended only while its proposal has no answer: one pressed meanwhile is read, not lost.」
    if (s.asking && s.proposal.length)
    {
        end["unanswered"] = true;
        end["proposal"] = s.proposal;
    }
    if (const failed = send(end, said, status, last))
    {
        // 「[Opus 5.5] Refused for its answer, which came with the refusal: that is the answer, read once.」
        if (status == 409 && s.asking && answersTo(said, s.proposal))
            return answered(session, said, s.proposal);
        // 「[Opus 5.5] Refused, and no answer to its proposal: nothing was pressed on it, whatever else the service said.」
        if (status == 409)
            return over(session, name, s, failed, last, true);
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
int over(string session, string name, Standing s, int failed, long last, bool unanswered = false)
{
    JSONValue said;
    int status;
    if (const unread = send(ask(name, "answer"), said, status, last))
        return unread;
    if (s.asking && s.proposal.length && answersTo(said, s.proposal))
        return answered(session, said, s.proposal);
    {
        // 「[Opus 5.5] Let go of only while it is still what this run read: a feed or proposal kept since stands.」
        auto hold = held(session);
        Standing now;
        if (readStanding(session, now) && now.proposal == s.proposal && now.put == s.put)
            dropStanding(session);
    }
    if (unanswered)
    {
        // 「[Opus 5.5] The answer read is of another start, or of a proposal asked since: whether this one was」
        // 「[Opus 5.5] pressed is not known, and nothing is said of it.」
        if (const why = unknownWhy(said, s.start, s.proposal))
            return .failed("answer", "whether it was pressed is not known", "the end of " ~ s.proposal ~ " was refused, and " ~ why);
        writeln(`{"approved":null}`);
        return 0;
    }
    return failed;
}

/// 「[Opus 5.5] Why the answer read cannot say proposal of start was not pressed; none where it says so: the same」
/// 「[Opus 5.5] start, and no answer kept of another proposal.」
string unknownWhy(JSONValue said, string start, string proposal)
{
    if (said.type != JSONType.object || "start" !in said || said["start"].type != JSONType.string || start.length == 0
            || said["start"].str != start)
        return "the answer read is of another start than the one it was asked in";
    if ("answer" !in said || "proposal" !in said || said["proposal"].type != JSONType.string || said["proposal"].str == proposal)
        return null;
    return "the answer kept is of " ~ said["proposal"].str ~ ", asked since";
}

/// 「[Opus 5.5] The press is the answer, printed. The activity goes on until the service closes it, fed meanwhile.」
int answered(string session, JSONValue said, string proposal)
{
    Standing s;
    auto hold = held(session);
    // 「[Opus 5.5] What is kept is let go of only while it is still this proposal's: another asked since stands.」
    if (readStanding(session, s) && s.proposal == proposal)
    {
        if ("closes" in said && said["closes"].type == JSONType.integer)
        {
            s.due = said["closes"].integer;
            s.asking = false;
            s.proposal = "";
            keepStanding(session, s);
        }
        else
            dropStanding(session);
    }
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
// "make it so the system cannot lie"
/// 「[Opus 5.5] Vouches for the key the phone attested last: from then on the service takes from the phone only what that」
/// 「[Opus 5.5] key signed. The key's id is printed, as the service names it.」
int trust()
{
    JSONValue asked = ["event": "trust", "phone": environment.get("ACTIVITY_PHONE", phoneDefault)];
    JSONValue said;
    if (const failed = send(asked, said))
        return failed;
    writeln(said.toString);
    return 0;
}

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
        return refused("service", "the service was not asked", "ACTIVITY_SERVICE is " ~ url ~ ", and activity speaks to the service over https alone");
    char[4096] path;
    Key key;
    SacredError why;
    scope (exit)
        why.release();
    if (!defaultKeyPath(path[], why) || !readKey(path.ptr, key, why))
        return why.made ? passed(why, "activity key") : failed("key", "the service was not asked", "the key was not read, and there was no memory to say why");

    // 「[Opus 5.5] Too early is the phone not having said the activity's own token yet: asked again, a」
    // 「[Opus 5.5] minute at most, each time signed anew.」
    import core.thread : Thread;
    import std.datetime.systime : Clock;

    const now = Clock.currTime.toUnixTime;
    if (until > 0 && left(until) <= Duration.zero)
        return failed(asked["event"].str, "the service was not asked", "its time ran out before the service was asked: " ~ asked["event"].str);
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
            auto no = answeredBy(asked["event"].str, answered.length ? answered : "the service answered " ~ status.to!string ~ " and said nothing");
            shown(no, no.source != "remote-notification-service");
            // 「[Opus 5.5] Printed as it came; read as well, where it is JSON, for what the refusal says.」
            try
                said = parseJSON(answered.length ? answered : "{}");
            catch (JSONException e)
                said = JSONValue.init;
            return 1;
        }
        try
            said = parseJSON(answered.length ? answered : "{}");
        catch (JSONException e)
            return failed(asked["event"].str, "what the service answered was not read", "the service answered no JSON: " ~ answered.idup);
        return 0;
    }
}

/// 「[Opus 5.5] Whether until has come, as a request to the service counts it: with less than a second left, no」
/// 「[Opus 5.5] request is made by then, so the time is up.」
bool reached(long until)
{
    return left(until) < 1.seconds;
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
        return why.made ? passed(why, "activity sign") : failed("sign", "the service was not asked", "it was not signed, and there was no memory to say why");

    auto http = HTTP(url);
    http.method = HTTP.Method.post;
    http.addRequestHeader("authorization", value.idup);
    http.addRequestHeader("content-type", "application/json");
    // 「[Opus 5.5] What is left of until to the millisecond, less what curl was measured running past its own」
    // 「[Opus 5.5] timeout against a service that never answered (34 to 125ms): none left is no request.」
    const remains = until > 0 ? left(until) - 250.msecs : 20.seconds;
    if (remains < 1.msecs)
        return failed(asked["event"].str, "the service was not asked", "its time ran out before the service was asked: " ~ asked["event"].str);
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
        return failed(asked["event"].str, "the service was not asked", "the service was not reached: " ~ e.msg);
    status = http.statusLine.code;
    answered = got;
    return 0;
}

import std.conv : to;
import core.time : Duration, msecs, seconds;

import dq.sign : defaultKeyPath, Key, readKey;
import sacred_error : SacredError;
import shown : answeredBy, failed, passed, refused, shown;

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
    assert(unknownWhy(parseJSON(`{"start":"S","answer":{"action":{}},"proposal":"P2"}`), "S", "P1") == "the answer kept is of P2, asked since");
    assert(unknownWhy(parseJSON(`{"start":"S","answer":{"action":{}},"proposal":"P1"}`), "S", "P1") is null, "its own answer");
    assert(unknownWhy(parseJSON(`{"start":"S"}`), "S", "P1") is null, "no answer kept");
    assert(unknownWhy(parseJSON(`{"start":"S","closes":5}`), "S", "P1") is null, "closed, no answer kept");
    assert(unknownWhy(parseJSON(`{"start":"T"}`), "S", "P1") !is null, "started anew");
    assert(unknownWhy(parseJSON(`{}`), "S", "P1") !is null, "a read that names no start");
    assert(unknownWhy(parseJSON(`{"start":"S"}`), "", "P1") !is null, "a standing kept before starts were named");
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

unittest
{
    import std.file : mkdirRecurse, rmdirRecurse, tempDir;
    import std.path : buildPath;

    const home = buildPath(tempDir, "activity-standing");
    mkdirRecurse(buildPath(home, ".qntx", "sessions", "ses-1"));
    const was = environment.get("HOME", "");
    environment["HOME"] = home;
    scope (exit)
    {
        environment["HOME"] = was;
        rmdirRecurse(home);
    }
    keepStanding("ses-1", Standing(100, "building", true, "f", "P1", 5, "S"));
    Standing s;
    assert(readStanding("ses-1", s));
    assert(s == Standing(100, "building", true, "f", "P1", 5, "S"), "the standing is read as it was kept, its start with it");
}
