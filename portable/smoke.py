"""Offline PTY smoke test. Keeps the fixture for inspection."""
import os, pty, select, struct, termios, fcntl, tempfile, subprocess, json
root=tempfile.mkdtemp()
print('Test store:',root)
feed=os.path.join(root,'feed.xml')
with open(feed,'w') as f:
    f.write('<rss><channel><title>Demo</title><item><title>First</title><description>Alpha</description></item><item><title>Second</title><description>Beta</description></item></channel></rss>')
args=['./nnw-portable','--store',root]
subprocess.run(args+['--add',feed],check=True)
pid,fd=pty.fork()
if not pid:
    fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',32,100,0,0))
    os.execv(args[0],args+['--offline'])
def wait(needle):
    buf=b''
    while needle not in buf:
        assert select.select([fd],[],[],4)[0],buf[-500:]
        buf+=os.read(fd,65536)
wait(b'Alpha')
os.write(fd,b'j')
wait(b'Beta')
os.write(fd,b'smq')
wait(b"\033[?1049l")
assert os.waitpid(pid,0)[1]==0
with open(os.path.join(root,'state.json')) as f:
    a,b=json.load(f)['Items']
assert a['Seen'] and b['Star'] and not b['Seen']
print('Offline PTY OK')

fresh=tempfile.mkdtemp()
pid,fd=pty.fork()
if not pid:
    fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',32,100,0,0))
    os.execv(args[0],[args[0],'--store',fresh])
wait(b'Welcome to nnw')
os.write(fd,b'F')
wait(b'Subscriptions')
os.write(fd,b'a\r')
wait(b'HTTPS URL')
os.write(fd,os.fsencode(feed)+b'\r')
wait(b'Subscribed')
os.write(fd,b'q\rr')
wait(b'Alpha')
os.write(fd,b'q')
wait(b"\033[?1049l")
assert os.waitpid(pid,0)[1]==0
print("First run + add + refresh OK")

# First is read; Second is unread and starred from the earlier test.
pid,fd=pty.fork()
if not pid:
    fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',32,100,0,0))
    os.execv(args[0],args+['--offline'])
wait(b'All Articles')
for key,label in [(b'2',b'Beta'),(b'm',b'No matching headlines'),(b'3',b'2 read'),(b'4',b'Beta'),(b's',b'No matching headlines'),(b'1',b'Alpha')]:
    os.write(fd,key)
    wait(label)
os.write(fd,b'q')
wait(b"\033[?1049l")
assert os.waitpid(pid,0)[1]==0
print("All, unread, read and starred views OK")
