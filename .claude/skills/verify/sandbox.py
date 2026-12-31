#!/usr/bin/env python3
"""An isolated OpenCode (two servers, a Desktop app, synthetic sessions) to verify /ref in. macOS."""

import base64, json, os, shutil, signal, socket, subprocess, sys, tempfile, time, urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
ROOT = Path(tempfile.gettempdir()).resolve() / "another-verify"
STATE = ROOT / "state.json"
APP = os.environ.get("OPENCODE_APP", "/Applications/OpenCode.app/Contents/MacOS/OpenCode")
CLI = os.environ.get("OPENCODE_CLI") or shutil.which("opencode", path=f"{Path.home()}/.opencode/bin") or shutil.which("opencode")
SOCK = str(ROOT / "app.sock")


def env(name, **extra):
    """The whole environment of a sandboxed process: nothing of the caller's is passed on."""
    base = ROOT / name
    dirs = {"HOME": "home", "OPENCODE_CONFIG_DIR": "config", "XDG_CONFIG_HOME": "xdg", "XDG_STATE_HOME": "state",
            "XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "RUNE_DIRS_ROOT": "dirs"}
    for folder in dirs.values():
        (base / folder).mkdir(parents=True, exist_ok=True)
    return {**{key: str(base / folder) for key, folder in dirs.items()},
            "PATH": f"{REPO}/bin:/usr/bin:/bin:/usr/sbin:/sbin", "TMPDIR": tempfile.gettempdir(), "LANG": "en_US.UTF-8",
            "TERM": "xterm-256color", "OPENCODE_DISABLE_AUTOUPDATE": "1", "OPENCODE_SERVER_PASSWORD": name, **extra}


def spawn(name, args, environment):
    log = open(ROOT / f"{name}.log", "ab")
    return subprocess.Popen(args, env=environment, cwd=ROOT, stdout=log, stderr=log, start_new_session=True).pid


def api(server, path, body=None):
    request = urllib.request.Request(server["url"] + path, data=None if body is None else json.dumps(body).encode())
    request.add_header("authorization", "Basic " + base64.b64encode(f"opencode:{server['name']}".encode()).decode())
    request.add_header("content-type", "application/json")
    with urllib.request.urlopen(request, timeout=10) as response:
        return json.load(response)


def serve(name):
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        port = probe.getsockname()[1]
    server = {"name": name, "url": f"http://127.0.0.1:{port}"}
    (ROOT / name / "config").mkdir(parents=True)
    # No provider is usable, so watch cards and stray prompts never reach a model.
    (ROOT / name / "config/opencode.json").write_text(json.dumps(
        {"policies": [{"action": "provider.use", "resource": "*", "effect": "deny"}]}))
    server["pid"] = spawn(name, [CLI, "serve", "--hostname", "127.0.0.1", "--port", str(port)], env(name))
    for _ in range(100):
        try:
            api(server, "/api/session")
            break
        except OSError:
            time.sleep(0.2)
    else:
        sys.exit(f"server {name} did not answer; see {ROOT / name}.log")
    opened = subprocess.run(["lsof", "-p", str(server["pid"]), "-Fn"], capture_output=True, text=True).stdout
    databases = [line[1:] for line in opened.splitlines() if line.endswith(".db")]
    if not databases or any(not path.startswith(str(ROOT)) for path in databases):
        os.kill(server["pid"], signal.SIGKILL)
        sys.exit(f"server {name} is not using only its own database: {databases}")
    return server


def seed(server, title, directory, question, answer):
    directory.mkdir(parents=True, exist_ok=True)
    session = api(server, "/api/session", {"title": title, "location": {"directory": str(directory)}})["data"]
    exported = api(server, f"/api/experimental/session/{session['id']}/export")["data"]
    now = int(time.time() * 1000)
    stamp = f"{now:x}{os.urandom(4).hex()}"
    exported["messages"] = [
        {"id": f"msg_{stamp}a", "type": "user", "time": {"created": now}, "text": question},
        {"id": f"msg_{stamp}b", "type": "assistant", "time": {"created": now + 1, "completed": now + 2},
         "agent": "build", "model": {"providerID": "opencode", "id": "synthetic"}, "finish": "stop",
         "content": [{"type": "text", "text": answer}]},
    ]
    # Importing over an existing session keeps it unchanged, so replace it.
    urllib.request.urlopen(urllib.request.Request(
        f"{server['url']}/api/session/{session['id']}", method="DELETE",
        headers={"authorization": "Basic " + base64.b64encode(f"opencode:{server['name']}".encode()).decode()}), timeout=10)
    api(server, "/api/experimental/session/import",
        {"info": exported["info"], "messages": exported["messages"], "location": {"directory": str(directory)}})
    return session["id"]


def seed_claude(directory):
    folder = ROOT / "a" / "home" / ".claude" / "projects" / "synthetic"
    folder.mkdir(parents=True, exist_ok=True)
    now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    rows = [{"type": role, "sessionId": "11111111-1111-4111-8111-111111111111", "cwd": str(directory), "timestamp": now,
             "message": {"role": role, "content": [{"type": "text", "text": text}]}}
            for role, text in (("user", "Pagination cursor fix"), ("assistant", "The cursor skipped one row."))]
    (folder / "11111111-1111-4111-8111-111111111111.jsonl").write_text("".join(json.dumps(row) + "\n" for row in rows))


def another(*args, capture=False):
    state = json.loads(STATE.read_text())
    return subprocess.run([str(REPO / "bin/another"), *args], env=env("a", ANOTHER_OPENCODE2_CONFIG_DIR=str(ROOT / "a/config")),
                          cwd=state["project"], capture_output=capture, text=True, check=True).stdout


def run(program, *args):
    """Become `another` (this build) or `opencode` (the TUI, on server a) inside the sandbox."""
    state = json.loads(STATE.read_text())
    if program == "another":
        binary = str(REPO / "bin/another")
    else:
        binary, args = CLI, ("--server", state["a"]["url"], "--session", state["current"], *args)
    os.chdir(state["project"])
    os.execve(binary, [binary, *args], env("a"))


def up():
    if ROOT.exists():
        sys.exit(f"{ROOT} exists; run `down` first")
    for needed in (REPO / "bin/another", Path(APP), Path(CLI or "/missing-opencode")):
        if not needed.exists():
            sys.exit(f"missing {needed} (bin/another comes from `make build`)")
    ROOT.mkdir()
    state = {"project": str(ROOT / "project"), "pids": []}

    def save():
        STATE.write_text(json.dumps(state))

    save()
    config = ROOT / "a/xdg/another/config.json"
    config.parent.mkdir(parents=True)
    config.write_text(json.dumps({"version": 1, "enabled_providers": ["opencode", "claude-code"]}))
    project = Path(state["project"])
    project.mkdir()
    subprocess.run(["git", "init", "-q", str(project)], check=True)
    a = serve("a")
    state["pids"].append(a["pid"]); save()
    b = serve("b")
    state["pids"].append(b["pid"]); state["a"], state["b"] = a, b; save()
    seed(a, "Webhook retry backoff", project, "Why do webhook retries pile up? heliotrope", "Backoff had no jitter.")
    seed(a, "Invoice export elsewhere", ROOT / "elsewhere", "Export invoices as CSV", "Added a CSV writer.")
    seed(b, "Remote cache eviction", ROOT / "remote", "Why is the cache cold? vermilion", "Eviction ran on every write.")
    seed_claude(project)
    current = seed(a, "Current conversation", project, "This is where /ref runs.", "Ready.")
    state["current"] = current; save()
    another("integrations", "install", "opencode", "--kind", "recall")
    another("index", "update", capture=True)  # /ref reads the cached index only
    app = spawn("app", [APP, "--inspect-socket", SOCK, "--inspect-background", "--size", "1280x800",
                        "--directory", str(project), "--session", current],
                env("a", OPENCODE_SERVER_URL=a["url"], OPENCODE_SERVER_USERNAME="opencode"))
    state["pids"].append(app); save()
    for _ in range(100):
        if os.path.exists(SOCK):
            break
        time.sleep(0.2)
    else:
        sys.exit(f"Desktop did not open its inspect socket; see {ROOT}/app.log")
    if shutil.which("inscreen"):
        time.sleep(2)
        subprocess.run(["inscreen", "move", str(app)])
    print(f"ready: {ROOT}\nserver b: {b['url']} password b")


def down():
    if not STATE.exists():
        shutil.rmtree(ROOT, ignore_errors=True)
        return
    pids = json.loads(STATE.read_text())["pids"]
    for sig in (signal.SIGTERM, signal.SIGKILL):
        for pid in pids:
            try:
                os.killpg(pid, sig)
            except (ProcessLookupError, PermissionError):
                pass
        time.sleep(2)
    shutil.rmtree(ROOT, ignore_errors=True)


def rpc(method, params=None):
    with socket.socket(socket.AF_UNIX) as connection:
        connection.settimeout(20)
        connection.connect(SOCK)
        connection.sendall((json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params or {}}) + "\n").encode())
        answer = b""
        while b"\n" not in answer:
            chunk = connection.recv(65536)
            if not chunk:
                break
            answer += chunk
    reply = json.loads(answer)
    if "error" in reply:
        raise RuntimeError(f"{method}: {reply['error']['message']}")
    return reply["result"]


def snap(path):
    Path(path).unlink(missing_ok=True)
    rpc("snap", {"path": str(Path(path).resolve())})


def elements():
    # A background window draws no frames on its own; a capture forces one.
    snap(ROOT / "frame.png")
    return rpc("tree")["tree"]["elements"]


def screen():
    return "\n".join(f"{e.get('role', '')} | {e.get('text') or ''} | {e.get('label') or ''} | {e.get('key') or ''}"
                     for e in elements() if e.get("text") or e.get("label")).replace("\u2068", "").replace("\u2069", "")


def click(target):
    """Click the middle of the topmost element whose key, label or text is `target`."""
    until = time.time() + 10
    while True:
        drawn = elements()
        for kind in ("key", "label", "text"):
            matches = [e for e in drawn if (e.get(kind) or "").strip("\u2068\u2069") == target]
            if matches:
                rpc("input", {"event": {"type": "click", "key": matches[-1]["path"]}})
                time.sleep(0.5)
                return
        if time.time() > until:
            raise RuntimeError(f"nothing on screen is called {target!r}")
        time.sleep(0.25)


def type_text(text):
    """Reaches the composer and OpenCode's own fields; fields inside a plugin dialog need a focused window."""
    rpc("input", {"event": {"type": "ime", "commit": text}})
    time.sleep(0.5)


def press(name, *modifiers):
    rpc("input", {"event": {"type": "key", "name": name, **{m: True for m in modifiers}}})
    time.sleep(0.5)


def expect(what, present=(), absent=(), seconds=20):
    until = time.time() + seconds
    while True:
        seen = screen()
        missing = [t for t in present if t not in seen]
        extra = [t for t in absent if t in seen]
        if not missing and not extra:
            print(f"PASS {what}", flush=True)
            return seen
        if time.time() > until:
            snap(ROOT / "failure.png")
            sys.exit(f"FAIL {what}\n  missing: {missing}\n  unexpected: {extra}\n  screenshot: {ROOT}/failure.png")
        time.sleep(0.5)


def dialog(seen):
    return seen[seen.find("plugin-dialog-another-sessions.ref"):]


def choose(select, option):
    click(select)
    click(option)


def open_ref(words=""):
    click("prompt")
    type_text(f"/ref {words}")
    press("Enter")


def check():
    b = json.loads(STATE.read_text())["b"]
    expect("Desktop offers the installed plugin", ['Enable plugin "another sessions"?', "server-write"], seconds=40)
    click("plugin-trust-enable")
    expect("plugin accepted", absent=["plugin-trust-card"])

    press(",", "cmd")
    click("settings-nav-servers")
    click("settings-add-server")
    click("popup-item-add")
    click("dialog-server-method")
    click("Server address")
    type_text(b["url"])
    press("Tab")
    type_text("second")
    press("Tab")
    press("b")  # the password; a secure field takes keys, not composed text
    click("dialog-server-submit")
    expect("second server connected", ["second", b["url"]], absent=["dialog-server-submit"])
    press("Escape")

    open_ref()
    expect("/ref opens with this project's other conversations",
           ["Reference or watch a session", "Webhook retry backoff", "Pagination cursor fix", "Claude"],
           absent=["Invoice export elsewhere", "Remote cache eviction", "No conversations"])
    if "Current conversation" in dialog(screen()).split("\n", 1)[1]:
        sys.exit("FAIL the current conversation is listed")

    choose("Scope", "All projects")
    expect("All projects adds the other directory", ["Invoice export elsewhere"])
    choose("Project", "elsewhere (1)")
    expect("project select narrows to one directory", ["Invoice export elsewhere"], absent=["Webhook retry backoff", "Pagination cursor fix"])
    snap(ROOT / "project.png")
    choose("Project", "Any project")
    choose("Scope", "second")
    expect("second server lists its conversations", ["Remote cache eviction", "second"], absent=["Webhook retry backoff"])
    click("Remote cache eviction")
    expect("comment step previews the remote conversation", ["Reference into Current conversation", "# Remote cache eviction", "OpenCode on second", "Attach"])
    click("Back")
    click("Close")
    open_ref("heliotrope")
    expect("/ref <words> searches inside conversations",
           ["Messages matching", "Webhook retry backoff"], absent=["Pagination cursor fix", "Remote cache eviction"])
    click("Watch")
    expect("eye button watches", ["Stop watching"])
    click("Stop watching")
    expect("eye button unwatches", absent=["Stop watching"])

    click("Webhook retry backoff")
    expect("comment step previews the conversation", ["From Webhook retry backoff", "# Webhook retry backoff"])
    click("Attach")
    expect("Attach puts a quote card in the composer",
           ["OpenCode · Webhook retry backoff"], absent=["plugin-dialog-another-sessions.ref"])
    state = json.loads(STATE.read_text())
    messages = api(state["a"], f"/api/experimental/session/{state['current']}/export")["data"]["messages"]
    if [m["type"] for m in messages].count("user") != 1:
        sys.exit("FAIL something was sent to the current conversation")
    snap(ROOT / "composer.png")
    print(f"OK; screenshot: {ROOT}/composer.png")


def main():
    command, *args = sys.argv[1:] or ["help"]
    if command == "up": up()
    elif command == "down": down()
    elif command == "check": check()
    elif command == "screen": print(screen())
    elif command == "click": click(args[0])
    elif command == "type": type_text(args[0])
    elif command == "key": press(*args)
    elif command == "snap": snap(args[0])
    elif command == "run": run(*args)
    else:
        sys.exit("usage: sandbox.py up|check|down|screen|click T|type T|key NAME [cmd shift]|snap FILE|run another|opencode ARGS")


if __name__ == "__main__":
    main()
