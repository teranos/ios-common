// "Small cli for getting Live Activities to start, be fed, and stopped."
// "Designed for use by agents."
// "An active activity can serve as a form of communication between an afk human and an agent."
//
// 「[Fable 5.2] Every command is one call of remote-notification-service's contract (proto/rns), signed by」
// 「[Fable 5.2] ~/.qntx/key as dq signs. What the service answers is printed as JSON; what it refused is」
// 「[Fable 5.2] printed as the Error it made, exit 1.」
// "but in reality the service should own this"
module activity;

import core.time : seconds;
import std.json;
import std.process : environment;
import std.stdio : writeln;

import dq.sign : defaultKeyPath, Key, readKey;
import google.protobuf;
import google.protobuf.struct_ : Struct;
import google.protobuf.timestamp : Timestamp;
import rns.v1.rns;
import sacred_error : SacredError;
import shown : failed, passed, refused, refusedBy, shown;

/// 「[Opus 5.5] Where the service is, and the phone it reaches.」
enum serviceDefault = "https://gslfpfzwf4dls5ske3sdxu5i4m0wpmnf.lambda-url.eu-central-1.on.aws";
enum phoneDefault = "operator";

/// 「[Fable 5.2] The contract's ActivityService, as Connect paths it: its calls are named after it.」
enum activityService = "/rns.v1.ActivityService/";
enum a2a2hService = "/rns.v1.A2A2HService/";
enum approvalService = "/rns.v1.ApprovalService/";

/// 「[Opus 5.5] The caller cant go longer than 25 minutes.」
enum lastsSeconds = 25 * 60;

/// 「[Fable 5.2] How long the service is given to answer one call.」
enum answersWithin = 20.seconds;

/// 「[Opus 5.5] How often an ask reads whether it is answered: each read is one call of the contract.」
enum readsEvery = 2.seconds;

enum catalog = "https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json";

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
        return args.length != 3 ? refused("start", "nothing was started", "activity start takes one word, less than 8 characters") : start(name, args[2], startAt(environment.get("HOME", ""), session));
    case "feed":
        return args.length != 3 ? refused("feed", "nothing was fed", "activity feed takes what it displays, as one argument") : feed(name, args[2], sessionAt(environment.get("HOME", ""), session));
    case "ask":
        return args.length != 3 ? refused("ask", "nothing was asked", "activity ask takes its yes or no question, as one argument") : ask(name, args[2], sessionAt(environment.get("HOME", ""), session));
    case "end":
        return args.length != 2 ? refused("end", "nothing was ended", "activity end takes nothing more") : end(name, startAt(environment.get("HOME", ""), session));
    case "a2a2h":
        return a2a2h(name, args[2 .. $]);
    case "approval":
        return approval(name, args[2 .. $], sessionAt(environment.get("HOME", ""), session));
    default:
        return usage();
    }
}

int usage()
{
    refused("usage", "nothing was done", "activity start <word> | activity feed <what it displays> | activity ask <yes or no question> | activity end | activity a2a2h start <B> <a2ui> | activity a2a2h feed <a2ui> [<title>] | activity a2a2h answer [<after>] | activity a2a2h end | activity approval ask <word> <question> | activity approval end");
    return 2;
}

// "so an approval is its own thing, and should be an rns thing, and should require face id"
int approval(string name, string[] args, string at)
{
    if (args.length == 3 && args[0] == "ask")
        return approves(name, args[1], args[2], at);
    if (args.length == 1 && args[0] == "end")
        return unasked(at);
    refused("approval", "nothing was done", "activity approval ask <word> <question> | activity approval end");
    return 2;
}

/// 「[Opus 5.6] What a denied approval exits with: what a yes was asked for is not done after `&&`.」
enum denied = 3;

/// 「[Opus 5.6] How long before an ask that never reached the service is made again.」
enum againAfter = 10.seconds;

ApprovalServiceAskRequest wanting(string approval, string word, string question, string phone, long due)
{
    import std.datetime.systime : SysTime;

    auto asked = new ApprovalServiceAskRequest;
    asked.approval = approval;
    asked.phone = phone;
    asked.word = word;
    asked.question = question;
    asked.ends = Timestamp(SysTime.fromUnixTime(due));
    return asked;
}

int approves(string name, string word, string question, string at)
{
    import core.thread : Thread;
    import std.datetime.systime : Clock;
    import std.datetime.timezone : UTC;
    import std.file : FileException, write;
    import std.path : buildPath;

    const now = Clock.currTime(UTC());
    const approval = name ~ "-" ~ now.toISOExtString;
    auto asked = wanting(approval, word, question, environment.get("ACTIVITY_PHONE", phoneDefault), now.toUnixTime + lastsSeconds);
    // 「[Opus 5.6] Kept before it is asked, so an end finds it while the ask is held.」
    const kept = buildPath(at, "approval");
    try
        write(kept, approval);
    catch (FileException e)
        return refused("approval ask", "nothing was asked", kept ~ " was not written: " ~ e.msg);
    while (true)
    {
        ApprovalServiceAskResponse said;
        bool unheard;
        if (const failed = call("Ask", asked, said, approvalService, &unheard))
        {
            // 「[Opus 5.6] The question may stand on the phone: it is asked on, and the service says when its time is over.」
            if (!unheard || (Clock.currTime + againAfter).toUnixTime >= now.toUnixTime + lastsSeconds)
                return failed;
            Thread.sleep(againAfter);
            continue;
        }
        if (said.answer == Approval.APPROVAL_UNSPECIFIED)
            continue;
        const yes = said.answer == Approval.APPROVAL_APPROVED;
        writeln(yes ? "approved" : "denied");
        return yes ? 0 : denied;
    }
}

int unasked(string at)
{
    import std.path : buildPath;

    const kept = buildPath(at, "approval");
    string approval, why;
    if (!keptStart(kept, approval, why))
        return refused("approval end", "nothing was ended", why);
    if (approval.length == 0)
        return refused("approval end", "nothing was ended", "no approval is kept at " ~ kept ~ ": activity approval ask keeps one");
    auto asked = new ApprovalServiceEndRequest;
    asked.approval = approval;
    ApprovalServiceEndResponse said;
    if (const failed = call("End", asked, said, approvalService))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

// "Agent to agent messages get their own contract in remote notification service."
int a2a2h(string name, string[] args)
{
    if (args.length == 3 && args[0] == "start")
        return speak(name, args[1], args[2]);
    if ((args.length == 2 || args.length == 3) && args[0] == "feed")
        return says(name, args[1], args.length == 3 ? args[2] : "");
    if ((args.length == 1 || args.length == 2) && args[0] == "answer")
        return pressed(name, args.length == 2 ? args[1] : "0");
    if (args.length == 1 && args[0] == "end")
        return unspoken(name);
    refused("a2a2h", "nothing was done", "activity a2a2h start <B> <a2ui> | activity a2a2h feed <a2ui> [<title>] | activity a2a2h answer [<after>] | activity a2a2h end");
    return 2;
}

/// 「[Opus 5.6] The a2ui as it was typed: one message, or an array of them.」
bool messages(string typed, out Struct[] a2ui, out string why)
{
    JSONValue said;
    try
        said = parseJSON(typed);
    catch (JSONException e)
        return fail(why, "the a2ui is no JSON: " ~ e.msg);
    const one = said.type == JSONType.object;
    if (!one && said.type != JSONType.array)
        return fail(why, "the a2ui is a message or an array of them, and this is neither");
    foreach (message; one ? [said] : said.array)
    {
        if (message.type != JSONType.object)
            return fail(why, "each message of the a2ui is a JSON object, and one is " ~ message.toString);
        a2ui ~= new Struct(message);
    }
    return true;
}

A2A2HServiceStartRequest speaking(string name, string to, Struct[] a2ui, string phone)
{
    auto asked = new A2A2HServiceStartRequest;
    asked.activity = name;
    asked.to = to;
    asked.phone = phone;
    asked.title = name ~ " wants to speak to " ~ to;
    asked.a2ui = a2ui;
    return asked;
}

int speak(string name, string to, string typed)
{
    Struct[] a2ui;
    string why;
    if (!messages(typed, a2ui, why))
        return refused("a2a2h start", "nothing was started", why);
    A2A2HServiceStartResponse said;
    if (const failed = call("Start", speaking(name, to, a2ui, environment.get("ACTIVITY_PHONE", phoneDefault)), said, a2a2hService))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

A2A2HServiceFeedRequest saying(string name, Struct[] a2ui, string title)
{
    auto asked = new A2A2HServiceFeedRequest;
    asked.activity = name;
    asked.a2ui = a2ui;
    asked.title = title;
    return asked;
}

int says(string name, string typed, string title)
{
    Struct[] a2ui;
    string why;
    if (!messages(typed, a2ui, why))
        return refused("a2a2h feed", "nothing was fed", why);
    A2A2HServiceFeedResponse said;
    if (const failed = call("Feed", saying(name, a2ui, title), said, a2a2hService))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

bool answering(string name, string after, out A2A2HServiceAnswerRequest asked, out string why)
{
    import std.conv : ConvException, to;

    asked = new A2A2HServiceAnswerRequest;
    asked.activity = name;
    try
        asked.after = after.to!long;
    catch (ConvException e)
        return fail(why, after ~ " is no press's number: " ~ e.msg);
    return true;
}

int pressed(string name, string after)
{
    A2A2HServiceAnswerRequest asked;
    string why;
    if (!answering(name, after, asked, why))
        return refused("a2a2h answer", "no press was read", why);
    A2A2HServiceAnswerResponse said;
    if (const failed = call("Answer", asked, said, a2a2hService))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

int unspoken(string name)
{
    auto asked = new A2A2HServiceEndRequest;
    asked.activity = name;
    A2A2HServiceEndResponse said;
    if (const failed = call("End", asked, said, a2a2hService))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

// "the activity name will be derived from the Agent name"
/// 「[Opus 5.5] The name the session was given, as ground keeps it: the first line of」
/// 「[Opus 5.5] ~/.qntx/sessions/<session>/name (Ground-Code source/naming.d).」
bool sessionName(string home, string session, out string name, out string why)
{
    import std.algorithm : all;
    import std.ascii : isAlphaNum;
    import std.file : exists, FileException, readText;
    import std.path : buildPath;
    import std.string : lineSplitter, strip;
    import std.utf : UTFException;

    if (session.length == 0)
        return fail(why, "CLAUDE_CODE_SESSION_ID is not set, so this is no agent session's");
    if (!session.all!(c => isAlphaNum(c) || c == '-' || c == '_'))
        return fail(why, "CLAUDE_CODE_SESSION_ID " ~ session ~ " is no session's id");
    const at = buildPath(home, ".qntx", "sessions", session, "name");
    if (!exists(at))
        return fail(why, at ~ " is not there: the session has no name yet, and ground name gives it one");
    string kept;
    // 「[Fable 5.2] There and not read, or let go of between the look and the read: said as why, never thrown.」
    try
        kept = readText(at);
    catch (FileException e)
        return fail(why, at ~ " was not read: " ~ e.msg);
    catch (UTFException e)
        return fail(why, at ~ " is no text: " ~ e.msg);
    foreach (line; kept.lineSplitter)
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

/// 「[Opus 5.5] The island's A2UI surface. What the island draws of it (island/widget/IslandWidget.swift, Read)」
/// 「[Opus 5.5] is the Pill's title and the lead Approval's says: the Pill's title is what it was fed, the」
/// 「[Opus 5.5] agent's name until then.」
JSONValue surface(string name, string text, long due, bool asking = false)
{
    JSONValue approval = parseJSON(`{"id":"waits","component":"Approval","checks":[],"value":{"@path":"/stands"},"says":"","options":[]}`);
    approval["title"] = text.length ? text : name;
    // "the only configuration we will allow … is the mode where 4a and 4d are available, it will be a binary choice one"
    // 「[Opus 5.5] Pressed, it stands (island/shared/Shown.swift, Leaves): the agent goes on feeding it.」
    if (asking)
    {
        approval["says"] = name ~ " asks";
        approval["options"].array ~= parseJSON(`{"label":"yes","means":"yes","steps":[{"says":"Approved","settles":"stands"}]}`);
        approval["options"].array ~= parseJSON(`{"label":"no","means":"no","steps":[{"says":"Denied","settles":"stands"}]}`);
    }
    approval["action"] = parseJSON(`{"event":{"name":"decided","context":{"stands":{"@path":"/stands"}}}}`);
    approval["action"]["event"]["context"]["waits"] = "activity/" ~ name;
    // 「[Opus 5.5] A press says the proposal it was made on: the service takes it as the answer to that one alone.」
    if (asking)
        approval["action"]["event"]["context"]["proposal"] = text;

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
    return message;
}

// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
// "which is what you start it with."
/// 「[Fable 5.2] What a start asks of the service, at now in unix seconds.」
StartRequest starting(string name, string word, string phone, long now)
{
    import std.datetime.systime : SysTime;

    const due = now + lastsSeconds;
    auto asked = new StartRequest;
    asked.activity = name;
    asked.phone = phone;
    asked.word = word;
    asked.title = name;
    asked.body_ = name ~ " started";
    asked.a2ui = [new Struct(surface(name, "", due))];
    // "When the time expires, it's gone"
    asked.ends = Timestamp(SysTime.fromUnixTime(due));
    return asked;
}

int start(string name, string word, string at)
{
    import std.conv : to;
    import std.datetime.systime : Clock;
    import std.file : FileException, write;
    import std.path : buildPath, dirName;

    auto asked = starting(name, word, environment.get("ACTIVITY_PHONE", phoneDefault), Clock.currTime.toUnixTime);
    StartResponse said;
    if (const failed = call("Start", asked, said))
        return failed;
    writeln(said.toJSONValue.toString);
    try
        write(at, said.start);
    catch (FileException e)
        return refused("start", name ~ " was started, and its start was not kept for its end", at ~ " was not written: " ~ e.msg);
    // 「[Opus 5.5] What it displays carries its end: each feed and ask after says the same one.」
    const ends = buildPath(dirName(at), "ends");
    try
        write(ends, asked.ends.toUnixTime.to!string);
    catch (FileException e)
        return refused("start", name ~ " was started, and its end was not kept for its feeds", ends ~ " was not written: " ~ e.msg);
    return 0;
}

/// 「[Opus 5.5] The folder ground keeps the session's own files in: its name, its start, its end, what it fed.」
string sessionAt(string home, string session)
{
    import std.path : buildPath;

    return buildPath(home, ".qntx", "sessions", session);
}

/// 「[Opus 5.5] The end the start was given, kept in the session at at. False, with why, where none is kept or it」
/// 「[Opus 5.5] is no time.」
bool endsAt(string at, out long due, out string why)
{
    import std.conv : ConvException, to;
    import std.path : buildPath;

    const kept = buildPath(at, "ends");
    string said;
    if (!keptStart(kept, said, why))
        return false;
    if (said.length == 0)
        return fail(why, "no end is kept at " ~ kept ~ ": activity start keeps one");
    try
        due = said.to!long;
    catch (ConvException e)
        return fail(why, kept ~ " holds " ~ said ~ ", which is no time: " ~ e.msg);
    return true;
}

/// 「[Opus 5.5] What a feed asks of the service: it is named by what it displays, so an ask names it the same.」
FeedRequest feeding(string name, string text, long due)
{
    auto asked = new FeedRequest;
    asked.activity = name;
    asked.name = text;
    asked.a2ui = [new Struct(surface(name, text, due))];
    return asked;
}

// "and you need to give it at least 6 seconds, before you decide to start the 1st feed"
// "and a feed has a queue of 1"
/// 「[Opus 5.5] The service holds the call until it is displayed, or will never be.」
int feed(string name, string text, string at)
{
    import std.file : FileException, write;
    import std.path : buildPath;

    long due;
    string why;
    if (!endsAt(at, due, why))
        return refused("feed", "nothing was fed", why);
    FeedResponse said;
    if (const failed = call("Feed", feeding(name, text, due), said))
        return failed;
    writeln(said.toJSONValue.toString);
    const fed = buildPath(at, "fed");
    try
        write(fed, text);
    catch (FileException e)
        return refused("feed", name ~ " was fed, and what it displays was not kept for an ask", fed ~ " was not written: " ~ e.msg);
    return 0;
}

/// 「[Opus 5.5] What an ask asks of the service: the question, of the feed displayed, with yes and no to press.」
AskRequest asking(string name, string question, string of, long due)
{
    auto asked = new AskRequest;
    asked.activity = name;
    asked.proposal = question;
    asked.of = of;
    asked.a2ui = [new Struct(surface(name, question, due, true))];
    return asked;
}

// "same rule for approval, but for an approval a feed needs to have been displayed first."
int ask(string name, string question, string at)
{
    import std.path : buildPath;

    long due;
    string of, why;
    if (!endsAt(at, due, why))
        return refused("ask", "nothing was asked", why);
    if (!keptStart(buildPath(at, "fed"), of, why))
        return refused("ask", "nothing was asked", why);
    // 「[Opus 5.5] The start this session kept: the answer is read of it, and of no start begun since.」
    string start;
    if (!keptStart(buildPath(at, "start"), start, why))
        return refused("ask", "nothing was asked", why);
    if (start.length == 0)
        return refused("ask", "nothing was asked", "no start of " ~ name ~ " is kept at " ~ buildPath(at, "start") ~ ": activity start keeps one");
    AskResponse said;
    if (const failed = call("Ask", asking(name, question, of, due), said))
        return failed;
    writeln(said.toJSONValue.toString);
    return answerTo(name, question, start, due);
}

// "The island's press is the answer, `activity ask` reads it"
// "Answer says what was pressed. The caller asks; the service never calls back." (rns.proto)
// "no, the caller cant go longer than 25 min"
/// 「[Opus 5.5] The press that answers question, printed as the service read it. Unpressed by due, it is said so.」
int answerTo(string name, string question, string start, long due)
{
    import core.thread : Thread;
    import std.algorithm.comparison : min;
    import std.datetime.systime : Clock, SysTime;

    auto asked = new AnswerRequest;
    asked.activity = name;
    while (true)
    {
        const left = due - Clock.currTime.toUnixTime;
        if (left <= 0)
            return refused("ask", question ~ " was not answered", "nothing was pressed in the activity's time, which ended at " ~ SysTime.fromUnixTime(due).toISOExtString);
        AnswerResponse said;
        if (const failed = call("Answer", asked, said))
            return failed;
        if (said.start != start)
            return refused("ask", question ~ " was not answered", start ~ " is over: " ~ said.start ~ " was started since");
        if (said.proposal == question && answered(said))
        {
            writeln(said.toJSONValue.toString);
            return 0;
        }
        Thread.sleep(min(readsEvery, left.seconds));
    }
}

/// 「[Opus 5.5] Whether what the service read holds a press.」
bool answered(const AnswerResponse said)
{
    return said.answer !is null && said.answer.option.length > 0;
}

/// 「[Opus 5.5] Where the session keeps the start its activity was given: its end ends that start, and no other」
/// 「[Opus 5.5] started under the name since.」
string startAt(string home, string session)
{
    import std.path : buildPath;

    return buildPath(home, ".qntx", "sessions", session, "start");
}

/// 「[Opus 5.5] The start kept at at, or none where none is kept. False, with why, where one is there and is not read.」
bool keptStart(string at, out string start, out string why)
{
    import std.file : exists, FileException, readText;
    import std.string : strip;
    import std.utf : UTFException;

    if (!at.exists)
        return true;
    try
        start = readText(at).strip;
    catch (FileException e)
        return fail(why, at ~ " was not read: " ~ e.msg);
    catch (UTFException e)
        return fail(why, at ~ " is no text: " ~ e.msg);
    return true;
}

/// 「[Opus 5.5] What an end asks of the service, at now in unix seconds: what it displays last is the agent's」
/// 「[Opus 5.5] name, with no time left.」
EndRequest ending(string name, long now, string start)
{
    auto asked = new EndRequest;
    asked.activity = name;
    asked.a2ui = [new Struct(surface(name, "", now))];
    asked.start = start;
    return asked;
}

/// 「[Opus 5.5] The start an end names, kept at at. An end names the start it ends: with none kept, the start going」
/// 「[Opus 5.5] under the name may be another's. False, with why, where none is kept or it is not read.」
bool startToEnd(string name, string at, out string start, out string why)
{
    if (!keptStart(at, start, why))
        return false;
    if (start.length == 0)
        return fail(why, "no start of " ~ name ~ " is kept at " ~ at ~ ", so there is no start to end");
    return true;
}

int end(string name, string at)
{
    import std.datetime.systime : Clock;

    string start, why;
    if (!startToEnd(name, at, start, why))
        return refused("end", "nothing was ended", why);
    EndResponse said;
    if (const failed = call("End", ending(name, Clock.currTime.toUnixTime, start), said))
        return failed;
    writeln(said.toJSONValue.toString);
    return 0;
}

/// 「[Fable 5.2] One call of the contract, signed for the service alone and said in protobuf. 0 where the」
/// 「[Fable 5.2] service did what was asked, with its answer in said; otherwise 1, the Error printed whole.」
/// 「[Opus 5.6] unheard is that the service was not reached, or broke, and said neither yes nor no to it.」
int call(Asked, Said)(string named, Asked asked, out Said said, string contract = activityService, bool* unheard = null)
{
    import std.algorithm.searching : endsWith, startsWith;
    import std.array : array;
    import std.conv : to;

    string service = environment.get("ACTIVITY_SERVICE", serviceDefault);
    // 「[Opus 5.5] What is signed and what was fed never cross the wire in the clear.」
    if (!service.startsWith("https://"))
        return refused(named, "the service was not asked", "ACTIVITY_SERVICE is " ~ service ~ ", and activity speaks to the service over https alone");
    while (service.endsWith("/"))
        service = service[0 .. $ - 1];
    char[4096] path;
    Key key;
    SacredError why;
    scope (exit)
        why.release();
    if (!defaultKeyPath(path[], why) || !readKey(path.ptr, key, why))
        return why.made ? passed(why, "activity key") : failed("key", "the service was not asked", "the key was not read, and there was no memory to say why");

    int status;
    ubyte[] whole;
    if (const failed = post(service ~ contract ~ named, key, asked.toProtobuf.array, named, status, whole, why))
    {
        if (unheard !is null)
            *unheard = failed == unreached;
        return 1;
    }
    if (status != 200)
    {
        auto no = refusedBy(named, status, cast(const(char)[]) whole);
        const its = no.source == "remote-notification-service";
        if (unheard !is null)
            *unheard = !its;
        // 「[Opus 5.5] The service's own Error is in the service's CloudWatch already; any other answer is activity's finding.」
        return shown(no, !its);
    }
    try
        said = whole.fromProtobuf!Said;
    catch (ProtobufException e)
        return failed(named, "what the service answered was not read", "the service answered 200 with " ~ whole.length.to!string ~ " bytes that are no " ~ Said.stringof ~ ": " ~ e.msg);
    return 0;
}

/// 「[Opus 5.6] What post answers where the request went out and no answer came, or it never went out.」
enum unreached = 2;

/// 「[Fable 5.2] One POST of a Connect unary call (https://connectrpc.com/docs/protocol#unary-request), with the」
/// 「[Fable 5.2] status and the bytes it was answered with.」
int post(string url, ref const Key key, const(ubyte)[] said, string named, out int status, out ubyte[] answered, ref SacredError why)
{
    import dq.sign : authorization;
    import std.net.curl : CurlException, HTTP;

    char[2048] buf;
    char[] value;
    if (!authorization(buf[], url, "activity", key, value, why))
        return why.made ? passed(why, "activity sign") : failed("sign", "the service was not asked", "it was not signed, and there was no memory to say why");

    auto http = HTTP(url);
    http.method = HTTP.Method.post;
    http.addRequestHeader("authorization", value.idup);
    http.addRequestHeader("connect-protocol-version", "1");
    http.operationTimeout = answersWithin;
    // 「[Opus 5.5] Never sent on: a redirect, to http:// above all, is answered as its status. In Phobos uint.max」
    // 「[Opus 5.5] sets curl's followlocation to 0 (std/net/curl.d, maxRedirects).」
    http.maxRedirects = uint.max;
    // 「[Fable 5.2] The body's type is said here and nowhere else: Phobos says one of its own with the body it is」
    // 「[Fable 5.2] given (std/net/curl.d, postData), and the service takes a call by its type.」
    http.setPostData(said, "application/proto");
    ubyte[] got;
    http.onReceive = (ubyte[] data) { got ~= data; return data.length; };
    try
        http.perform();
    catch (CurlException e)
    {
        failed(named, "the service was not asked", "the service was not reached: " ~ e.msg);
        return unreached;
    }
    status = http.statusLine.code;
    answered = got;
    return 0;
}

unittest
{
    // 「[Opus 5.5] Read before a press, the answer is unset; pressed, it holds the option.」
    auto read = new AnswerResponse;
    assert(!answered(read));
    read.answer = new Answer;
    assert(!answered(read));
    read.answer.option = "yes";
    assert(answered(read));
}

unittest
{
    auto create = surface("Perf", "building", 100)["createSurface"];
    assert(create["surfaceId"].str == "activity/Perf");
    assert(create["metadata"]["due"].integer == 100);
    assert(create["components"][1]["title"].str == "building");
    assert(create["components"][1]["options"].array.length == 0);
    assert(create["dataModel"]["title"].str == "building", "what it was fed is the Pill's title, which is drawn");
    assert(create["components"][1]["says"].str == "");
    assert(surface("Perf", "", 100)["createSurface"]["dataModel"]["title"].str == "Perf", "the agent's name until it is fed");
}

unittest
{
    import std.array : array;

    auto asked = starting("Perf", "garden", "phone", 1000);
    assert(asked.activity == "Perf" && asked.phone == "phone" && asked.word == "garden", "the word goes as it was given: the service owns its rule");
    assert(asked.title == "Perf" && asked.body_ == "Perf started");
    assert(asked.ends.toUnixTime == 1000 + lastsSeconds, "it ends when its time expires");
    assert(asked.a2ui.length == 1);
    auto displayed = asked.a2ui[0].toJSONValue;
    assert(displayed["createSurface"]["surfaceId"].str == "activity/Perf");
    assert(displayed["createSurface"]["metadata"]["due"].floating == 1000 + lastsSeconds);

    // 「[Fable 5.2] As the wire carries it: read back from its bytes, it is the start that was asked.」
    auto bytes = asked.toProtobuf.array;
    auto back = bytes.fromProtobuf!StartRequest;
    assert(back.word == "garden" && back.body_ == "Perf started" && back.ends.toUnixTime == asked.ends.toUnixTime);
    assert(back.a2ui[0].toJSONValue == displayed);
}

unittest
{
    import std.array : array;

    auto asked = ending("Perf", 2000, "did:key:z/Perf#0");
    assert(asked.activity == "Perf" && asked.start == "did:key:z/Perf#0" && asked.unanswered.length == 0);
    auto displayed = asked.a2ui[0].toJSONValue;
    assert(displayed["createSurface"]["surfaceId"].str == "activity/Perf");
    assert(displayed["createSurface"]["metadata"]["due"].floating == 2000, "no time left");
    auto bytes = asked.toProtobuf.array;
    auto back = bytes.fromProtobuf!EndRequest;
    assert(back.activity == "Perf" && back.start == "did:key:z/Perf#0" && back.a2ui[0].toJSONValue == displayed);
}

// 「[Opus 5.5] The start a session's activity was given is the one its end names; none kept names none.」
unittest
{
    import std.algorithm.searching : canFind;
    import std.file : mkdirRecurse, rmdirRecurse, tempDir, write;
    import std.path : buildPath;

    const home = buildPath(tempDir, "activity-start");
    mkdirRecurse(buildPath(home, ".qntx", "sessions", "ses-1"));
    scope (exit)
        rmdirRecurse(home);
    string start, why;
    assert(keptStart(startAt(home, "ses-1"), start, why) && start.length == 0, "none kept names none");
    write(startAt(home, "ses-1"), "did:key:z/Perf#0");
    assert(keptStart(startAt(home, "ses-1"), start, why) && start == "did:key:z/Perf#0");
    mkdirRecurse(startAt(home, "ses-2"));
    assert(!keptStart(startAt(home, "ses-2"), start, why) && why.canFind("was not read"), "one there and not read is said, not thrown");
    assert(!startToEnd("Perf", startAt(home, "ses-none"), start, why) && why.canFind("no start of Perf is kept"), "with no start kept, nothing is ended");
    assert(startToEnd("Perf", startAt(home, "ses-1"), start, why) && start == "did:key:z/Perf#0", "the start kept is the one ended");
}

unittest
{
    import std.algorithm.searching : canFind;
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
    mkdirRecurse(buildPath(home, ".qntx", "sessions", "ses-3", "name"));
    assert(!sessionName(home, "ses-3", name, why) && why.canFind("was not read"), "a name that is there and is not read is said, not thrown");
}

// 「[Fable 5.2] What the wire carries, asked of a listener here: one content type, the contract's, and the body as it was given.」
unittest
{
    import core.thread : Thread;
    import std.algorithm.searching : canFind, count;
    import std.conv : to;
    import std.socket : InternetAddress, Socket, SocketOption, SocketOptionLevel, SocketSet, TcpSocket;
    import std.string : splitLines, toLower;

    auto listener = new TcpSocket;
    listener.bind(new InternetAddress("127.0.0.1", InternetAddress.PORT_ANY));
    listener.listen(1);
    const port = (cast(InternetAddress) listener.localAddress).port;
    string heard;
    // 「[Opus 5.5] The listener waits as long as the call does, and no longer: a call that never comes is a failed」
    // 「[Opus 5.5] test, not one that never ends.」
    auto serving = new Thread({
        auto waiting = new SocketSet;
        waiting.add(listener);
        if (Socket.select(waiting, null, null, answersWithin) <= 0)
            return;
        auto one = listener.accept();
        one.setOption(SocketOptionLevel.SOCKET, SocketOption.RCVTIMEO, answersWithin);
        char[4096] buf;
        while (!heard.canFind("\r\n\r\n\x01\x02\x03"))
        {
            const n = one.receive(buf[]);
            if (n <= 0)
                break;
            heard ~= buf[0 .. n].idup;
        }
        one.send("HTTP/1.1 200 OK\r\ncontent-length: 2\r\nconnection: close\r\n\r\nok");
        one.close();
    });
    serving.start();
    scope (exit)
        listener.close();

    Key key;
    SacredError why;
    scope (exit)
        why.release();
    int status;
    ubyte[] answered;
    const failed = post("http://127.0.0.1:" ~ port.to!string ~ activityService ~ "Start", key, [1, 2, 3], "Start", status, answered, why);
    serving.join();
    assert(failed == 0 && status == 200 && answered == cast(ubyte[]) "ok");
    const said = heard.splitLines;
    assert(said[0] == "POST /rns.v1.ActivityService/Start HTTP/1.1", said[0]);
    assert(said.count!(l => l.toLower.canFind("content-type:")) == 1, "one content type: " ~ heard);
    assert(said.canFind!(l => l.toLower == "content-type: application/proto"), "the contract's: " ~ heard);
    assert(said.canFind!(l => l.toLower == "connect-protocol-version: 1"));
    assert(said.canFind!(l => l.toLower.canFind("authorization: signed ")));
}

// 「[Opus 5.5] A feed is named by what it displays; an ask asks yes or no of the feed it names.」
unittest
{
    import std.array : array;

    auto fed = feeding("Perf", "building", 3000);
    assert(fed.activity == "Perf" && fed.name == "building");
    auto shown = fed.a2ui[0].toJSONValue["createSurface"];
    assert(shown["components"][1]["title"].str == "building" && shown["components"][1]["options"].array.length == 0);
    assert(shown["metadata"]["due"].floating == 3000, "the end its start was given");
    auto bytes = fed.toProtobuf.array;
    assert(bytes.fromProtobuf!FeedRequest.name == "building");

    auto asked = asking("Perf", "Restart K's QNTX now?", "building", 3000);
    assert(asked.activity == "Perf" && asked.proposal == "Restart K's QNTX now?" && asked.of == "building");
    auto question = asked.a2ui[0].toJSONValue["createSurface"]["components"][1];
    assert(question["title"].str == "Restart K's QNTX now?" && question["says"].str == "Perf asks");
    assert(question["options"].array.length == 2 && question["options"][0]["label"].str == "yes" && question["options"][1]["label"].str == "no");
    assert(question["action"]["event"]["context"]["proposal"].str == "Restart K's QNTX now?", "a press says the proposal it was made on");
    assert("proposal" !in fed.a2ui[0].toJSONValue["createSurface"]["components"][1]["action"]["event"]["context"].object);
}

// 「[Opus 5.5] The end a start kept is what each feed and ask says; none kept, nothing is fed.」
unittest
{
    import std.algorithm.searching : canFind;
    import std.file : mkdirRecurse, rmdirRecurse, tempDir, write;
    import std.path : buildPath;

    const home = buildPath(tempDir, "activity-ends");
    mkdirRecurse(sessionAt(home, "ses-1"));
    scope (exit)
        rmdirRecurse(home);
    long due;
    string why;
    assert(!endsAt(sessionAt(home, "ses-1"), due, why) && why.canFind("no end is kept"));
    write(buildPath(sessionAt(home, "ses-1"), "ends"), "3000");
    assert(endsAt(sessionAt(home, "ses-1"), due, why) && due == 3000);
    write(buildPath(sessionAt(home, "ses-1"), "ends"), "soon");
    assert(!endsAt(sessionAt(home, "ses-1"), due, why) && why.canFind("no time"));
}

unittest
{
    import std.algorithm.searching : canFind;
    import std.array : array;

    Struct[] a2ui;
    string why;
    assert(messages(`{"says":"one"}`, a2ui, why) && a2ui.length == 1, why);
    a2ui = null;
    assert(messages(`[{"says":"one"},{"says":"two"}]`, a2ui, why) && a2ui.length == 2, why);
    auto asked = speaking("Rose", "Tulip", a2ui, "phone");
    auto bytes = asked.toProtobuf.array;
    auto back = bytes.fromProtobuf!A2A2HServiceStartRequest;
    assert(back.activity == "Rose" && back.to == "Tulip" && back.word.length == 0 && back.phone == "phone");
    assert(back.title == "Rose wants to speak to Tulip" && back.a2ui[1].toJSONValue["says"].str == "two");
    auto fed = saying("Rose", a2ui, "Rose has more to say");
    auto fedBytes = fed.toProtobuf.array;
    auto fedBack = fedBytes.fromProtobuf!A2A2HServiceFeedRequest;
    assert(fedBack.activity == "Rose" && fedBack.title == "Rose has more to say" && fedBack.a2ui.length == 2);
    A2A2HServiceAnswerRequest read;
    assert(answering("Rose", "1800000000001", read, why) && read.activity == "Rose" && read.after == 1_800_000_000_001, why);
    assert(!answering("Rose", "last", read, why) && why.canFind("no press's number"), why);
    foreach (wrong; ["one", `"one"`, `[1]`])
    {
        a2ui = null;
        assert(!messages(wrong, a2ui, why) && why.canFind("a2ui"), wrong);
    }
}

unittest
{
    import std.array : array;

    auto asked = wanting("Perf-1", "garden", "Water the garden?", "phone", 3000);
    auto bytes = asked.toProtobuf.array;
    auto back = bytes.fromProtobuf!ApprovalServiceAskRequest;
    assert(back.approval == "Perf-1" && back.phone == "phone" && back.word == "garden");
    assert(back.question == "Water the garden?" && back.ends.toUnixTime == 3000);
    auto said = new ApprovalServiceAskResponse;
    assert(said.answer == Approval.APPROVAL_UNSPECIFIED, "nothing pressed yet is no yes and no no");
}
