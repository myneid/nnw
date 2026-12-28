"""Live W toggle, offline cache and navigation, isolated from user feeds."""
import os, pty, select, struct, termios, fcntl, tempfile, subprocess, time
from xml.sax.saxutils import escape

root = tempfile.mkdtemp()
url = os.environ['NNW_TEST_ARTICLE']
feed = root + '/feed.xml'
with open(feed, 'w') as f:
    f.write('<rss><channel><title>Demo</title><item><title>First</title><link>'
            + escape(url) + '</link><description>SnippetOnly</description></item>'
            '<item><title>Second</title><description>SecondSnippet</description></item></channel></rss>')
args = ['./nnw-portable', '--store', root]
subprocess.run(args + ['--add', feed], check=True)
for opts in [[], ['--offline']]:
    pid, fd = pty.fork()
    if not pid:
        fcntl.ioctl(1, termios.TIOCSWINSZ, struct.pack('HHHH', 32, 108, 0, 0))
        os.execv(args[0], args + ['--read-only', '--no-images'] + opts)

    def wait(needle, key=b''):
        if key:
            os.write(fd, key)
        buf = b''
        end = time.monotonic() + 18
        while needle not in buf:
            assert select.select([fd], [], [], max(0, end-time.monotonic()))[0], buf[-400:]
            buf += os.read(fd, 65536)

    wait(b'SnippetOnly')
    wait(b'Web article', b'W')
    wait(b'SnippetOnly', b'W')
    wait(b'Web article', b'W')
    wait(b'SecondSnippet', b'j')
    wait(b'SnippetOnly', b'k')
    wait(b'\033[?1049l', b'q')
    assert os.waitpid(pid, 0)[1] == 0
    print('Reader toggle OK', opts, root)
