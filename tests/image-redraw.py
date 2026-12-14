"""Run in a private PTY, with no live feeds or publisher traffic."""
import fcntl, os, pty, select, struct, sys, termios, time

def check(options, count):
    pid, fd = pty.fork()
    if not pid:
        os.environ.pop("TMUX", None)
        os.environ["TERM"] = "xterm-256color"
        fcntl.ioctl(1, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 140, 0, 0))
        binary = sys.argv[1] if len(sys.argv)>1 else "./nnw"
        os.execv(binary, [binary, "--demo", "--kitty", *options])

    def frame(key=b""):
        if key:
            os.write(fd, key)
        data = bytearray()
        while select.select([fd], [], [], 0.2 if data else 3)[0]:
            chunk = os.read(fd, 65536)
            if not chunk:
                break
            data.extend(chunk)
        return data.count(b"_Ga=T,"), data.count(b"_Ga=d,")

    try:
        initial = frame()
        updates = [frame(b"r"), frame(b"R")]
        print(options, "initial", initial, "status updates", updates)
        assert initial == (count, 0)
        assert updates == [(0, 0)] * 2
        assert frame(b"j") == (count, count)
        assert frame(b"v") == (0, count)
        assert frame(b"v") == (count, 0)
    finally:
        os.write(fd, b"q")
        os.close(fd)
        os.waitpid(pid, 0)

check(["--plain-title"], 1)
check([], 2)
check(["--direct-kitty"], 2)
