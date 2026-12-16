#!/usr/bin/env python3
"""Exercise first-run command/search prompts through a real Unix PTY."""

import fcntl
import json
import os
import pty
import re
import select
import shlex
import shutil
import struct
import subprocess
import sys
import tempfile
import termios
import time


def assert_prompt_badge_has_contrast(frame):
    label = frame.find(b"COMMAND")
    if label < 0:
        raise RuntimeError("command prompt label was missing")
    sgr_sequences = re.findall(rb"\x1b\[([0-9;]*)m", frame[:label])
    for sequence in reversed(sgr_sequences):
        codes = [int(value) if value else 0 for value in sequence.split(b";")]
        foreground = background = None
        index = 0
        while index < len(codes):
            if codes[index] in (38, 48) and index + 2 < len(codes) and codes[index + 1] == 5:
                color = (5, codes[index + 2])
                if codes[index] == 38:
                    foreground = color
                else:
                    background = color
                index += 3
            elif codes[index] in (38, 48) and index + 4 < len(codes) and codes[index + 1] == 2:
                color = (2, codes[index + 2], codes[index + 3], codes[index + 4])
                if codes[index] == 38:
                    foreground = color
                else:
                    background = color
                index += 5
            else:
                index += 1
        if foreground is not None and background is not None:
            if foreground == background:
                raise RuntimeError("command prompt label uses identical foreground and background colors")
            return
    raise RuntimeError(
        "command prompt label did not render explicit foreground and background colors: "
        f"{frame[max(0, label - 180):label + 40]!r}"
    )


def visible_terminal_text(data):
    return re.sub(rb"\x1b\[[0-?]*[ -/]*[@-~]", b"", data)


def run_current_directory_chooser(binary, parent, shell="bash", cancel=False):
    cwd = os.path.join(parent, "empty\nchooser-folder")
    os.makedirs(cwd, exist_ok=True)
    history_home = tempfile.mkdtemp(prefix="ofiles-chooser-home-")
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
    env = os.environ.copy()
    env["TERM"] = os.environ.get("OFILES_TEST_TERM", "xterm-256color")
    env["HOME"] = history_home
    env["XDG_CONFIG_HOME"] = os.path.join(history_home, ".config")
    env["XDG_DATA_HOME"] = os.path.join(history_home, ".local", "share")
    env["OFILES_TRASH_MODE"] = "managed"
    os.makedirs(env["XDG_CONFIG_HOME"], exist_ok=True)
    os.makedirs(env["XDG_DATA_HOME"], exist_ok=True)
    if shell == "fish":
        shell_script = f'''function o
    set -l selected ({shlex.quote(binary)} --choose-dir --print0 $argv | string split0)
    if test (count $selected) -eq 1
        cd -- "$selected[1]"
    end
end
o --no-config {shlex.quote(cwd)}
printf 'OFILES_CHOSEN_BEGIN\\n%s\\nOFILES_CHOSEN_END\\n' "$PWD"
'''
        shell_args = ["fish", "--no-config", "-c", shell_script]
    else:
        shell_script = f'''o() {{
    local selected
    if IFS= read -r -d '' selected < <({shlex.quote(binary)} --choose-dir --print0 "$@"); then
        cd -- "$selected"
    fi
}}
o --no-config {shlex.quote(cwd)}
printf 'OFILES_CHOSEN_BEGIN\\n%s\\nOFILES_CHOSEN_END\\n' "$PWD"
'''
        shell_args = ["bash", "--noprofile", "--norc", "-c", shell_script]
    process = subprocess.Popen(
        shell_args,
        stdin=slave, stdout=subprocess.PIPE, stderr=slave, env=env, close_fds=True, cwd=parent,
    )
    os.close(slave)
    answered = set()
    output = bytearray()

    def answer_terminal_queries():
        for query, response in (
            (b"\x1b]11;?\x1b\\", b"\x1b]11;rgb:0000/0000/0000\x1b\\"),
            (b"\x1b[6n", b"\x1b[1;1R"),
        ):
            if query in output and query not in answered:
                answered.add(query)
                os.write(master, response)

    try:
        deadline = time.monotonic() + 5
        while b"Keyboard Help" not in output and time.monotonic() < deadline:
            ready, _, _ = select.select([master], [], [], 0.05)
            if ready:
                try:
                    output.extend(os.read(master, 65536))
                except OSError:
                    break
                answer_terminal_queries()
            if process.poll() is not None:
                break
        if b"Keyboard Help" not in output:
            raise RuntimeError("directory chooser did not render its initial screen")

        action = "q" if cancel else "\x13"
        os.write(master, action.encode("latin1"))
        deadline = time.monotonic() + 5
        while process.poll() is None and time.monotonic() < deadline:
            ready, _, _ = select.select([master], [], [], 0.05)
            if ready:
                try:
                    output.extend(os.read(master, 65536))
                except OSError:
                    break
                answer_terminal_queries()
        try:
            process.wait(timeout=1)
        except subprocess.TimeoutExpired as exc:
            raise RuntimeError("directory chooser did not exit after selection or cancellation") from exc
        if process.returncode != 0:
            raise RuntimeError(f"directory chooser exited with status {process.returncode}")
        captured_stdout, _ = process.communicate(timeout=1)
        expected_cwd = parent if cancel else cwd
        expected = (
            b"OFILES_CHOSEN_BEGIN\n"
            + os.fsencode(expected_cwd)
            + b"\nOFILES_CHOSEN_END\n"
        )
        if captured_stdout != expected:
            raise RuntimeError(
                f"the {shell} chooser function produced an unexpected working directory "
                f"after {'cancel' if cancel else 'selection'}: {captured_stdout!r}"
            )
    finally:
        if process.poll() is None:
            process.terminate()
            process.wait(timeout=2)
        os.close(master)
        shutil.rmtree(history_home, ignore_errors=True)


def run_profile(binary, name, cwd, config=None, width=80, height=30):
    if config and not os.path.isfile(config):
        raise RuntimeError(f"configuration for {name} does not exist: {config}")
    with open(os.path.join(cwd, "0-size-column-smoke.bin"), "wb") as fixture:
        fixture.write(b"x" * 1024)
    with open(os.path.join(cwd, "pty-output.txt"), "w", encoding="utf-8") as fixture:
        fixture.write("".join(f"OFILES_OUTPUT_{line:03d}\n" for line in range(80)))
    master, slave = pty.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", height, width, 0, 0))
    original = termios.tcgetattr(slave)
    env = os.environ.copy()
    env["TERM"] = os.environ.get("OFILES_TEST_TERM", "xterm-256color")
    if name == "bundled Lua rice":
        env["CLICOLOR_FORCE"] = "1"
        env.pop("NO_COLOR", None)
    env["SHELL"] = "/bin/sh"
    env["PS1"] = ""
    history_home = tempfile.mkdtemp(prefix="ofiles-pty-home-")
    env["HOME"] = history_home
    env["XDG_CONFIG_HOME"] = os.path.join(history_home, ".config")
    env["XDG_DATA_HOME"] = os.path.join(history_home, ".local", "share")
    env["OFILES_TRASH_MODE"] = "managed"
    editor_record = os.path.join(history_home, "editor-argument")
    editor_script = os.path.join(history_home, "test-editor")
    with open(editor_script, "w", encoding="utf-8") as script:
        script.write(
            "#!/usr/bin/env python3\n"
            "import pathlib, sys\n"
            f"pathlib.Path({json.dumps(editor_record)}).write_text(sys.argv[1], encoding='utf-8')\n"
        )
    os.chmod(editor_script, 0o700)
    env["VISUAL"] = editor_script
    opener_record = os.path.join(history_home, "opener-arguments.json")
    opener_script = os.path.join(history_home, "ofiles-pty-opener")
    with open(opener_script, "w", encoding="utf-8") as script:
        script.write(
            "#!/usr/bin/env python3\n"
            "import json, pathlib, sys\n"
            f"pathlib.Path({json.dumps(opener_record)}).write_text(json.dumps(sys.argv[1:]), encoding='utf-8')\n"
        )
    os.chmod(opener_script, 0o700)
    env["PATH"] = history_home + os.pathsep + env.get("PATH", "")
    args = [binary, "--no-config", "--cwd", cwd]
    if config:
        args = [binary, "--config", config, "--cwd", cwd]
    process = subprocess.Popen(
        args, stdin=slave, stdout=slave, stderr=slave,
        env=env, close_fds=True, cwd=cwd,
    )
    answered = set()

    def collect_until(marker, timeout=3):
        output = bytearray()
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            ready, _, _ = select.select([master], [], [], 0.05)
            if ready:
                try:
                    output.extend(os.read(master, 65536))
                except OSError:
                    break
            for query, response in (
                (b"\x1b]11;?\x1b\\", b"\x1b]11;rgb:0000/0000/0000\x1b\\"),
                (b"\x1b[6n", b"\x1b[1;1R"),
            ):
                if query in output and query not in answered:
                    answered.add(query)
                    os.write(master, response)
            if marker in output or marker in visible_terminal_text(output):
                # Consume the remainder of Bubble Tea's current frame before
                # the caller sends the next key. Otherwise a slow/fragmented
                # PTY write can race the next input on a loaded runner.
                settle_deadline = time.monotonic() + 0.05
                while time.monotonic() < settle_deadline:
                    ready, _, _ = select.select([master], [], [], 0.01)
                    if not ready:
                        break
                    try:
                        output.extend(os.read(master, 65536))
                    except OSError:
                        break
                    settle_deadline = time.monotonic() + 0.05
                    for query, response in (
                        (b"\x1b]11;?\x1b\\", b"\x1b]11;rgb:0000/0000/0000\x1b\\"),
                        (b"\x1b[6n", b"\x1b[1;1R"),
                    ):
                        if query in output and query not in answered:
                            answered.add(query)
                            os.write(master, response)
                return bytes(output)
        screen = visible_terminal_text(bytes(output)).decode("utf-8", "replace")
        raise RuntimeError(
            f"terminal did not render {marker.decode()} (received {len(output)} bytes; "
            f"shell_notice={b'Opening interactive shell' in screen.encode()}; "
            f"process_status={process.poll()}; tail={screen[-2500:]!r})"
        )

    try:
        collect_until(b"Keyboard Help")
        os.write(master, b":")
        command_frame = collect_until(b"COMMAND")
        if b"COMMAND" not in command_frame:
            raise RuntimeError("command prompt was not visible")
        if name == "bundled Lua rice":
            assert_prompt_badge_has_contrast(command_frame)
        if name == "minimal chrome" and b"CMD:" not in command_frame:
            command_frame += collect_until(b"CMD:")
        if name == "minimal chrome" and b"CMD:" not in command_frame:
            raise RuntimeError("minimal chrome command-mode status was not visible")

        os.write(master, b"g\t")
        completion_frame = collect_until(b"Commands:")
        if b"Commands:" not in completion_frame:
            raise RuntimeError("ambiguous command completion did not show its matches")
        os.write(master, b"\x1b")
        time.sleep(0.1)

        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"set hidden\r")
        command_result = collect_until(b".pty-smoke-hidden")
        if b".pty-smoke-hidden" not in command_result:
            raise RuntimeError("executed :set hidden command did not reveal the hidden fixture")

        chmod_path = os.path.join(cwd, "chmod smoke.txt")
        chmod_other_path = os.path.join(cwd, "chmod smoke two.txt")
        with open(chmod_path, "w", encoding="utf-8") as chmod_fixture:
            chmod_fixture.write("permission fixture\n")
        with open(chmod_other_path, "w", encoding="utf-8") as chmod_fixture:
            chmod_fixture.write("second permission fixture\n")
        original_chmod = os.stat(chmod_path).st_mode & 0o777
        original_other_chmod = os.stat(chmod_other_path).st_mode & 0o777
        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b'chmod 600 "chmod smoke.txt" "chmod smoke two.txt"\r')
        chmod_deadline = time.monotonic() + 5
        while (
            os.stat(chmod_path).st_mode & 0o777 != 0o600
            or os.stat(chmod_other_path).st_mode & 0o777 != 0o600
        ) and time.monotonic() < chmod_deadline:
            time.sleep(0.02)
        if os.stat(chmod_path).st_mode & 0o777 != 0o600 or os.stat(chmod_other_path).st_mode & 0o777 != 0o600:
            raise RuntimeError(":chmod did not apply the requested permissions to both paths")
        time.sleep(0.1)  # Let the UI process the permission result and directory refresh.
        os.write(master, b"u")
        undo_chmod_deadline = time.monotonic() + 5
        while os.stat(chmod_path).st_mode & 0o777 != original_chmod and time.monotonic() < undo_chmod_deadline:
            time.sleep(0.02)
        if os.stat(chmod_path).st_mode & 0o777 != original_chmod:
            raise RuntimeError("the first u did not restore the first path's original permissions")
        time.sleep(0.1)  # Let the UI consume the undo result before the next command.
        os.write(master, b"u")
        undo_chmod_deadline = time.monotonic() + 5
        while os.stat(chmod_other_path).st_mode & 0o777 != original_other_chmod and time.monotonic() < undo_chmod_deadline:
            time.sleep(0.02)
        if os.stat(chmod_other_path).st_mode & 0o777 != original_other_chmod:
            raise RuntimeError("the second u did not restore the second path's original permissions")
        time.sleep(0.1)

        created_tree = os.path.join(cwd, "pty-created-undo")
        created_file = os.path.join(created_tree, "nested", "created.txt")
        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"N pty-created-undo/ pty-created-undo/nested/created.txt\r")
        create_deadline = time.monotonic() + 5
        while not os.path.isfile(created_file) and time.monotonic() < create_deadline:
            time.sleep(0.02)
        if not os.path.isfile(created_file):
            raise RuntimeError(":N did not create the nested PTY fixture")
        with open(created_file, "w", encoding="utf-8") as created_fixture:
            created_fixture.write("edited after creation\n")
        time.sleep(0.1)  # Let the UI record the operation before asking for undo.
        os.write(master, b"u")
        undo_deadline = time.monotonic() + 5
        while os.path.exists(created_tree) and time.monotonic() < undo_deadline:
            time.sleep(0.02)
        if os.path.exists(created_tree):
            raise RuntimeError("u did not move the newly created tree to Trash")
        trashed_file = os.path.join(
            env["XDG_DATA_HOME"], "Trash", "files", "pty-created-undo", "nested", "created.txt"
        )
        with open(trashed_file, "r", encoding="utf-8") as trashed_fixture:
            if trashed_fixture.read() != "edited after creation\n":
                raise RuntimeError("undo did not preserve edits to the newly created tree")

        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"cd pty-subdir\r")
        # Wait for the path bar to prove navigation completed, then check its
        # unique child after the refreshed listing arrives.
        subdir_path = os.path.join(cwd, "pty-subdir")
        if name == "minimal chrome":
            collect_until(b"inside.txt")
        else:
            subdir_frame = collect_until(b"Path: " + os.fsencode(subdir_path) + b" ")
            if b"inside.txt" not in subdir_frame:
                collect_until(b"inside.txt")
        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"cd -\r")
        if name == "minimal chrome":
            # The parent column is hidden in this profile, so this uniquely
            # identifies a completed listing of the fixture's root folder.
            collect_until(b"alpha-smoke-match")
        else:
            collect_until(b"Path: " + os.fsencode(cwd) + b" ")

        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"shell\r")
        time.sleep(0.5)
        os.write(master, b"printf 'OFILES_PWD_BEGIN\\n%s\\nOFILES_PWD_END\\n' \"$PWD\"; exit\n")
        # The PTY echoes typed input, so require the exact executed pwd value
        # between output markers before sending ':' to resume the TUI.
        shell_output = collect_until(b"OFILES_PWD_END", timeout=5)
        expected_pwd = b"OFILES_PWD_BEGIN\r\n" + os.fsencode(cwd) + b"\r\nOFILES_PWD_END\r\n"
        if expected_pwd not in shell_output:
            screen = re.sub(rb"\x1b\[[0-?]*[ -/]*[@-~]", b"", shell_output).decode("utf-8", "replace")
            raise RuntimeError(
                "interactive shell did not start in the exact directory selected by :cd -; "
                f"shell output: {screen[-1200:]!r}"
            )
        time.sleep(0.1)
        os.write(master, b":")
        collect_until(b"COMMAND", timeout=5)
        os.write(master, b"\x1b")
        time.sleep(0.1)

        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"!cat pty-output.txt\r")
        collect_until(b"OFILES_OUTPUT_000", timeout=5)
        os.write(master, b"\x1b[F")  # End reaches the last page of captured output.
        collect_until(b"OFILES_OUTPUT_079")
        os.write(master, b"\x1b[H")  # Home returns to the first page.
        collect_until(b"OFILES_OUTPUT_000")
        os.write(master, b"\x1b")
        time.sleep(0.1)

        os.write(master, b"/")
        search_frame = collect_until(b"SEARCH")
        if b"SEARCH" not in search_frame:
            raise RuntimeError("search prompt was not visible")
        os.write(master, b"alpha-smoke-match")
        query_frame = collect_until(b"SEARCH (1)")
        if b"alpha-smoke-match" not in query_frame:
            raise RuntimeError("live search did not accept the query and reduce the fixture to one match")
        if name == "minimal chrome" and b"SEARCH: 1 match" not in query_frame:
            query_frame += collect_until(b"SEARCH: 1 match")
        if name == "minimal chrome" and b"SEARCH: 1 match" not in query_frame:
            raise RuntimeError("minimal chrome search-mode status was not visible")

        os.write(master, b"\r")  # Keep the one-item filter and return to normal mode.
        time.sleep(0.1)
        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b'open-with ofiles-pty-opener --label "value with spaces"\r')
        opener_deadline = time.monotonic() + 5
        while not os.path.isfile(opener_record) and time.monotonic() < opener_deadline:
            time.sleep(0.02)
        if not os.path.isfile(opener_record):
            raise RuntimeError(":open-with did not launch the configured PATH executable")
        # The child writes its record before it exits. Give Bubble Tea time to
        # resume the TUI before sending another key, or a slow runner can queue
        # input while the external process still owns the terminal.
        time.sleep(0.15)
        with open(opener_record, "r", encoding="utf-8") as record:
            opener_arguments = json.load(record)
        expected_opener_arguments = [
            "--label", "value with spaces",
            os.path.join(cwd, "alpha-smoke-match;$(touch pwned).txt"),
        ]
        if opener_arguments != expected_opener_arguments:
            raise RuntimeError(
                f":open-with arguments = {opener_arguments!r}, expected {expected_opener_arguments!r}"
            )
        if os.path.exists(os.path.join(cwd, "pwned")):
            raise RuntimeError(":open-with interpreted shell metacharacters in the filename")
        # ExecProcess suspends and resumes the TUI around the external app.
        # The next command prompt proves the app accepted input again; status
        # feedback itself is asserted by the focused App.Update unit test.

        os.write(master, b":")
        collect_until(b"COMMAND")
        os.write(master, b"fzf\r")
        finder_key_hint = b"ctrl+p/alt+j move" if name == "bundled Lua rice" else b"ctrl+p/ctrl+n move"
        collect_until(finder_key_hint)
        os.write(master, b"nav-target-")
        finder_frame = collect_until(b"2 matches")
        if b"2 matches" not in finder_frame:
            raise RuntimeError("current-folder fuzzy finder did not show both navigation fixtures")
        if name == "bundled Lua rice":
            os.write(master, b"\x1bj")  # Lua-remapped Alt+J selects the next result.
        else:
            os.write(master, b"\x0e")  # Ctrl+N selects the next fuzzy result.
        os.write(master, b"\r")
        time.sleep(0.1)
        os.write(master, b"r")
        collect_until(b"Rename File")
        os.write(master, b"\x7f" * len("nav-target-alpha.txt"))
        os.write(master, b"nav-target-picked.txt\r")
        rename_deadline = time.monotonic() + 5
        picked_path = os.path.join(cwd, "nav-target-picked.txt")
        while not os.path.isfile(picked_path) and time.monotonic() < rename_deadline:
            time.sleep(0.02)
        if not os.path.isfile(picked_path) or os.path.exists(os.path.join(cwd, "nav-target-alpha.txt")) or not os.path.isfile(os.path.join(cwd, "nav-target-beta.txt")):
            raise RuntimeError(
                "Ctrl+N did not select the expected second fuzzy result: "
                f"picked={os.path.isfile(picked_path)} "
                f"alpha={os.path.exists(os.path.join(cwd, 'nav-target-alpha.txt'))} "
                f"beta={os.path.isfile(os.path.join(cwd, 'nav-target-beta.txt'))}"
            )

        if name == "bundled Lua rice":
            init_path = os.path.join(os.path.dirname(config), "init.lua")
            os.write(master, b":")
            collect_until(b"COMMAND")
            os.write(master, b"config\r")
            editor_deadline = time.monotonic() + 5
            while not os.path.isfile(editor_record) and time.monotonic() < editor_deadline:
                time.sleep(0.05)
            if not os.path.isfile(editor_record):
                raise RuntimeError(":config did not launch the configured editor")
            with open(editor_record, "r", encoding="utf-8") as record:
                opened_config = record.read()
            if opened_config != init_path:
                raise RuntimeError(f":config opened {opened_config!r}, expected {init_path!r}")
            os.write(master, b":")
            collect_until(b"COMMAND")
            os.write(master, b"\x1b")
            time.sleep(0.1)

            with open(init_path, "r", encoding="utf-8") as init_file:
                init_lua = init_file.read()
            default_binding = 'command_mode = { ":" }'
            if default_binding not in init_lua:
                raise RuntimeError("bundled Lua profile has no default command-mode key to customize")
            size_binding = 'toggle_sizes = { "f6" }'
            if size_binding not in init_lua:
                raise RuntimeError("bundled Lua profile has no default size-column key to customize")
            with open(init_path, "w", encoding="utf-8") as init_file:
                init_lua = init_lua.replace(default_binding, 'command_mode = { ";" }', 1)
                init_lua = init_lua.replace(size_binding, 'toggle_sizes = { "f7" }', 1)
                init_file.write(init_lua)

            os.write(master, b"\x1b[15~")
            time.sleep(0.2)
            os.write(master, b";")
            if b"COMMAND" not in collect_until(b"COMMAND"):
                raise RuntimeError("reloaded Lua command-mode binding did not open its prompt")
            os.write(master, b"\x1b")
            time.sleep(0.1)

        size_key = b"\x1b[18~" if name == "bundled Lua rice" else b"\x1b[17~"
        os.write(master, size_key)  # F6 by default, or the Lua-remapped F7.
        size_marker = b"1.0K" if width >= 80 else b"18 B"
        size_frame = collect_until(size_marker)
        if size_marker not in size_frame:
            raise RuntimeError("F6 did not render the inline file-size column")

        os.write(master, b"q")
        if process.wait(timeout=3) != 0:
            raise RuntimeError(f"application exited with status {process.returncode}")
        restored = termios.tcgetattr(slave)
        if original[3] != restored[3]:  # lflags include canonical input and echo.
            raise RuntimeError("application did not restore terminal mode")
        finder_key = "Alt+J" if name == "bundled Lua rice" else "Ctrl+N"
        checks = f"command execution, :chmod, :open-with argument-safe external app handoff, create/undo, size-column toggle, live search, indexed fuzzy find with {finder_key} selection and rename, interactive shell return, captured output scrolling, clean quit, terminal restored"
        if name == "bundled Lua rice":
            checks += ", :config editor handoff, live Lua keymap reload"
        print(f"PTY smoke passed ({name}, {width}x{height}): {checks}")
    finally:
        if process.poll() is None:
            # Ctrl-C reaches the current foreground process (the app or its
            # interactive shell) through the PTY and lets Bubble Tea restore
            # the terminal before we fall back to terminating the app.
            try:
                os.write(master, b"\x03")
                process.wait(timeout=2)
            except (OSError, subprocess.TimeoutExpired):
                process.terminate()
                process.wait(timeout=3)
        os.close(master)
        os.close(slave)
        shutil.rmtree(history_home, ignore_errors=True)
        picked_path = os.path.join(cwd, "nav-target-picked.txt")
        original_path = os.path.join(cwd, "nav-target-alpha.txt")
        if os.path.isfile(picked_path) and not os.path.exists(original_path):
            os.rename(picked_path, original_path)


def main():
    binary = os.path.abspath(sys.argv[1] if len(sys.argv) > 1 else ".build/ofiles")
    # Source launchers build before running. Keep their build caches when the
    # application HOME is isolated below; native release binaries need no Go.
    with open(binary, "rb") as executable:
        source_launcher = executable.read(2) == b"#!"
    if source_launcher:
        for cache in ("GOMODCACHE", "GOCACHE"):
            if not os.environ.get(cache):
                os.environ[cache] = subprocess.check_output(
                    ["go", "env", cache], text=True
                ).strip()
    with tempfile.TemporaryDirectory(prefix="ofiles-pty-fixture-") as cwd:
        for name in ("alpha-smoke-match;$(touch pwned).txt", "beta-smoke-other", "nav-target-alpha.txt", "nav-target-beta.txt", ".pty-smoke-hidden"):
            with open(os.path.join(cwd, name), "w", encoding="utf-8") as fixture:
                fixture.write("PTY smoke fixture\n")
        os.mkdir(os.path.join(cwd, "pty-subdir"))
        with open(os.path.join(cwd, "pty-subdir", "inside.txt"), "w", encoding="utf-8") as fixture:
            fixture.write("Navigation fixture\n")
        run_profile(binary, "default", cwd)
        with tempfile.TemporaryDirectory(prefix="ofiles-pty-config-") as config_dir:
            config = os.path.join(config_dir, "config.json")
            with open(config, "w", encoding="utf-8") as config_file:
                json.dump({"first_run_done": False, "minimal_chrome": True}, config_file)
            run_profile(binary, "minimal chrome", cwd, config, width=60, height=16)
        with tempfile.TemporaryDirectory(prefix="ofiles-pty-lua-") as lua_root:
            lua_dir = os.path.join(lua_root, "config with spaces")
            os.mkdir(lua_dir)
            config = os.path.join(lua_dir, "config.json")
            with open(config, "w", encoding="utf-8") as config_file:
                json.dump({"first_run_done": False}, config_file)
            project_config = os.path.join(os.path.dirname(os.path.dirname(__file__)), "config")
            init_path = os.path.join(lua_dir, "init.lua")
            shutil.copy2(os.path.join(project_config, "init.lua"), init_path)
            with open(init_path, "r", encoding="utf-8") as init_file:
                init_lua = init_file.read()
            if 'finder_down = { "ctrl+n" }' not in init_lua:
                raise RuntimeError("bundled Lua starter has no default finder_down binding to remap")
            init_lua = init_lua.replace('finder_down = { "ctrl+n" }', 'finder_down = { "alt+j" }', 1)
            with open(init_path, "w", encoding="utf-8") as init_file:
                init_file.write(init_lua)
            shutil.copytree(os.path.join(project_config, "themes"), os.path.join(lua_dir, "themes"))
            palette_path = os.path.join(lua_dir, "themes", "catppuccin-mocha.lua")
            with open(palette_path, "r", encoding="utf-8") as palette_file:
                palette = palette_file.read()
            palette = palette.replace('highlight_dark = "#89b4fa"', 'highlight_dark = "#1e1e2e"', 1)
            with open(palette_path, "w", encoding="utf-8") as palette_file:
                palette_file.write(palette)
            run_profile(binary, "bundled Lua rice", cwd, config, width=60, height=16)
        run_current_directory_chooser(binary, cwd)
        print("PTY smoke passed (Bash chooser): empty folder and newline-safe NUL output")
        run_current_directory_chooser(binary, cwd, cancel=True)
        print("PTY smoke passed (Bash chooser cancel): shell directory unchanged")
        fish_path = shutil.which("fish")
        if not fish_path and os.environ.get("OFILES_REQUIRE_FISH") == "1":
            raise RuntimeError("Fish is required for this PTY smoke but was not found in PATH")
        if fish_path:
            run_current_directory_chooser(binary, cwd, shell="fish")
            print("PTY smoke passed (Fish chooser): empty folder and newline-safe NUL output")
            run_current_directory_chooser(binary, cwd, shell="fish", cancel=True)
            print("PTY smoke passed (Fish chooser cancel): shell directory unchanged")


if __name__ == "__main__":
    main()
