// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// "it lands in front of the user, contextually at the exact point of interaction as it happens."
//
// 「[Opus 5.5] Every error activity meets is a sacred Error: made here where it broke, or received as the service」
// 「[Opus 5.5] made it. It is printed whole on stderr, and what broke here is kept on the node, Sentry behind it.」
module shown;

import std.process : environment;
import std.stdio : stderr;

import sacred_error : Context, Origin, pass, SacredError, Severity, What;

/// 「[Opus 5.5] How long the node is given to take an Error, in seconds, before the command's own answer leaves.」
enum errorsWaitDefault = "2";

__gshared Origin origin = Origin("activity", &clock);

/// 「[Opus 5.5] The time an Error is made at, in UTC to the second.」
size_t clock(char[] into) @nogc nothrow
{
    import core.stdc.time : strftime, time, time_t, tm;
    import core.sys.posix.time : gmtime_r;

    time_t now = time(null);
    tm at;
    gmtime_r(&now, &at);
    return strftime(into.ptr, into.length, "%Y-%m-%dT%H:%M:%SZ", &at);
}

/// 「[Opus 5.5] What activity would not do as asked: the caller was told, at warn.」
int refused(string surface, string title, string why, string file = __FILE__, size_t line = __LINE__)
{
    auto e = origin.make(What(Severity.warn, Context(surface), title, why), file, line);
    return shown(e);
}

/// 「[Opus 5.5] What broke here: it went bad for the caller, at error, and the node keeps it.」
int failed(string surface, string title, string why, string file = __FILE__, size_t line = __LINE__)
{
    auto e = origin.make(What(Severity.error, Context(surface), title, why), file, line);
    return shown(e);
}

/// 「[Opus 5.5] An Error another layer of this process made, with this hop added.」
int passed(ref SacredError e, string hop, string file = __FILE__, size_t line = __LINE__)
{
    auto on = pass(e, hop, file, line);
    e.release();
    return shown(on);
}

/// 「[Opus 5.5] What the service answered with when it did not do what was asked. The service's own Error comes」
/// 「[Opus 5.5] back as it made it, and the service has put it in front of the person already; an answer that」
/// 「[Opus 5.5] is no Error is activity's own finding, and kept on the node.」
/// 「[Fable 5.2] The service refuses with Connect's error (https://connectrpc.com/docs/protocol#error-end-stream),」
/// 「[Fable 5.2] and carries its Error whole in a detail, as sacred-error writes one for A2A: a」
/// 「[Fable 5.2] google.protobuf.Struct under sacredError.」
SacredError refusedBy(string named, int status, const(char)[] answered)
{
    import std.conv : to;

    const carried = carriedIn(answered);
    const(char)[] error = carried.length ? carried : answered.length ? answered : "the service answered " ~ status.to!string ~ " and said nothing";
    auto received = origin.receive("remote-notification-service", error);
    auto on = pass(received, "activity " ~ named);
    received.release();
    return on;
}

/// 「[Fable 5.2] The Error a Connect error carries, as JSON; none where the answer is no Connect error or carries none.」
const(char)[] carriedIn(const(char)[] answered)
{
    import std.base64 : Base64, Base64Exception, Base64Impl;
    import std.json : JSONException, JSONType, parseJSON;
    import std.string : stripRight;

    import google.protobuf : fromProtobuf, ProtobufException;
    import google.protobuf.struct_ : Struct;

    // 「[Fable 5.2] Connect writes a detail's value as base64 with no padding, and a reader takes either.」
    alias Unpadded = Base64Impl!('+', '/', Base64.NoPadding);
    try
    {
        auto said = parseJSON(answered);
        if (said.type != JSONType.object)
            return null;
        auto details = "details" in said;
        if (details is null || details.type != JSONType.array)
            return null;
        foreach (detail; details.array)
        {
            if (detail.type != JSONType.object)
                continue;
            auto type = "type" in detail;
            auto value = "value" in detail;
            if (type is null || type.type != JSONType.string || type.str != "google.protobuf.Struct")
                continue;
            if (value is null || value.type != JSONType.string)
                continue;
            ubyte[] bytes = Unpadded.decode(value.str.stripRight("="));
            auto whole = bytes.fromProtobuf!Struct.toJSONValue;
            if (auto error = "sacredError" in whole)
                return error.toString;
        }
    }
    catch (JSONException)
    {
        // 「[Opus 5.5] No JSON is no Error: receive keeps the answer whole as activity's own finding.」
    }
    catch (Base64Exception)
    {
        // 「[Fable 5.2] A detail that does not decode carries no Error: receive keeps the answer whole.」
    }
    catch (ProtobufException)
    {
        // 「[Fable 5.2] The same of a detail that is no Struct.」
    }
    return null;
}

/// 「[Opus 5.5] Prints the Error whole and, at error or panic, hands it to the node: every one but what the service」
/// 「[Opus 5.5] made, which the service has handed already (keep false).」
int shown(ref SacredError e, bool keep = true)
{
    import core.stdc.stdlib : free;

    scope (exit)
        e.release();
    auto whole = e.json;
    if (whole is null)
    {
        stderr.writeln(`{"title":"an error was met and could not be written","why":"there was no memory to write it"}`);
        return 1;
    }
    scope (exit)
        free(whole.ptr);
    stderr.writeln(whole);
    if (keep && (e.severity == Severity.error || e.severity == Severity.panic))
        kept(e, whole);
    return 1;
}

/// 「[Opus 5.5] Hands the Error to the node whole, as an event the node keeps as its maker made it」
/// 「[Opus 5.5] (QNTX server/ix_sentry.go, sentWhole). What the node does not take is printed as its own Error.」
void kept(ref const SacredError e, const(char)[] whole)
{
    import core.time : seconds;
    import std.conv : ConvException, to;
    import std.json : JSONValue;
    import std.net.curl : CurlException, HTTP;
    import std.uuid : randomUUID;
    import sacred_report : readDsn;

    const node = environment.get("ACTIVITY_ERRORS_NODE", "");
    if (node.length == 0)
        return unkept(e, "ACTIVITY_ERRORS_NODE is not set: it names the node's ix/sentry as a DSN, https://activity@<node>/ix/sentry/1");
    auto dsn = readDsn(node);
    char[1024] buf;
    const urlLen = dsn.url(buf[]);
    if (urlLen == 0)
        return unkept(e, "ACTIVITY_ERRORS_NODE is " ~ node ~ ", and that is no DSN");
    const url = buf[0 .. urlLen].idup;
    const headerLen = dsn.header(buf[]);
    if (headerLen == 0)
        return unkept(e, "ACTIVITY_ERRORS_NODE is " ~ node ~ ", and it does not open an envelope");
    const header = buf[0 .. headerLen].idup;
    long wait;
    try
        wait = environment.get("ACTIVITY_ERRORS_WAIT", errorsWaitDefault).to!long;
    catch (ConvException x)
        return unkept(e, "ACTIVITY_ERRORS_WAIT is no whole number of seconds: " ~ x.msg);
    if (wait < 1)
        return unkept(e, "ACTIVITY_ERRORS_WAIT is " ~ wait.to!string ~ ", and the node is given a second at least");

    JSONValue event = [
        "event_id": JSONValue(randomUUID.toString.dup.removeDashes.idup),
        "level": JSONValue(e.severity == Severity.panic ? "fatal" : "error"),
        "platform": JSONValue("other"),
        "message": JSONValue(e.title.idup),
        "tags": JSONValue(["error_id": e.id.idup, "surface": e.context.surface.idup]),
    ];
    // 「[Opus 5.5] The Error goes in as it was written, never read back and written again.」
    const said = event.toString;
    const body = said[0 .. $ - 1] ~ `,"contexts":{"sacred_error":` ~ whole.idup ~ `}}`;
    const envelope = header ~ `{"type":"event","length":` ~ body.length.to!string ~ "}\n" ~ body ~ "\n";

    auto http = HTTP(url);
    http.method = HTTP.Method.post;
    http.addRequestHeader("content-type", "application/x-sentry-envelope");
    http.operationTimeout = wait.seconds;
    http.maxRedirects = uint.max;
    http.postData = envelope;
    char[] answered;
    http.onReceive = (ubyte[] data) { answered ~= cast(char[]) data; return data.length; };
    try
        http.perform();
    catch (CurlException x)
        return unkept(e, "the node at " ~ url ~ " was not reached: " ~ x.msg);
    const status = http.statusLine.code;
    if (status < 200 || status >= 300)
        unkept(e, "the node at " ~ url ~ " answered " ~ status.to!string ~ ": " ~ answered.idup);
}

/// 「[Opus 5.5] The node did not take it: said where it is met, and not handed on again.」
void unkept(ref const SacredError e, string why)
{
    import core.stdc.stdlib : free;

    auto no = origin.make(What(Severity.error, Context("errors"), "error " ~ e.id.idup ~ " was not kept on the node", why));
    scope (exit)
        no.release();
    auto whole = no.json;
    scope (exit)
        free(whole.ptr);
    stderr.writeln(whole is null ? "error " ~ e.id.idup ~ " was not kept on the node: " ~ why : whole.idup);
}

char[] removeDashes(char[] uuid)
{
    size_t n;
    foreach (c; uuid)
        if (c != '-')
            uuid[n++] = c;
    return uuid[0 .. n];
}

unittest
{
    import std.array : array;
    import std.base64 : Base64, Base64Impl;
    import std.json : JSONValue, parseJSON;

    import google.protobuf : toProtobuf;
    import google.protobuf.struct_ : Struct;

    // 「[Fable 5.2] A refusal as the service writes one: Connect's error, its Error whole in a detail.」
    alias Unpadded = Base64Impl!('+', '/', Base64.NoPadding);
    auto carried = new Struct(parseJSON(`{"sacredError":{"at":"2026-12-20T14:25:12Z","chain":[{"location":"remote-notification-service.(*service).Start:124","message":"Perf is started already","source":"remote-notification-service"}],"code":{"domain":"remote-notification-service","reason":"REASON_NAME_TAKEN"},"id":"remote-notification-service-1-1","severity":"SEVERITY_WARN","surface":"/rns.v1.ActivityService/Start","title":"Perf was not started"}}`));
    JSONValue detail = ["type": "google.protobuf.Struct", "value": cast(string) Unpadded.encode(carried.toProtobuf.array)];
    JSONValue refusal = ["code": "already_exists", "message": "Perf was not started"];
    refusal["details"] = [detail];

    auto e = refusedBy("Start", 409, refusal.toString);
    scope (exit)
        e.release();
    assert(e.source == "remote-notification-service", "the service's Error comes back as it made it");
    assert(e.id == "remote-notification-service-1-1");
    assert(e.trace.length == 1 && e.trace[0] == "activity Start", "with activity's hop");

    // 「[Fable 5.2] Connect's own error carries no Error of the service's: it is kept whole.」
    auto bare = refusedBy("Feed", 501, `{"code":"unimplemented","message":"rns.v1.ActivityService.Feed is not implemented"}`);
    scope (exit)
        bare.release();
    assert(bare.source == "activity", "an answer that is no Error is activity's own finding");
    assert(bare.raw == `{"code":"unimplemented","message":"rns.v1.ActivityService.Feed is not implemented"}`, "kept whole");

    auto none = refusedBy("Start", 502, "Internal Server Error");
    scope (exit)
        none.release();
    assert(none.source == "activity" && none.raw == "Internal Server Error", "kept whole");

    auto silent = refusedBy("Start", 502, "");
    scope (exit)
        silent.release();
    assert(silent.raw == "the service answered 502 and said nothing");
}
