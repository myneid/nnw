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
wait(b'Beta')
for key,label in [(b'm',b'1 unread'),(b'm',b'0 unread'),(b'2',b'No matching headlines'),(b'3',b'2 read'),(b'4',b'Beta'),(b's',b'No matching headlines'),(b'1',b'Alpha')]:
    os.write(fd,key)
    wait(label)
os.write(fd,b'q')
wait(b"\033[?1049l")
assert os.waitpid(pid,0)[1]==0
print("All, unread, read and starred views OK")

# Simulate the Mac queue without touching NetNewsWire. The first row is already read.
path=os.path.join(root,'state.json')
with open(path) as f:
    state=json.load(f)
state['Origin']='netnewswire||'
import copy
for n in range(3):
    item=copy.deepcopy(state['Items'][0])
    item.update(ID=str(n),Title='Story '+str(n),Seen=False,Body='Content '+str(n))
    state['Items'].append(item)
with open(path,'w') as f:
    json.dump(state,f)
def unread_run(extra,steps):
    global fd
    pid,fd=pty.fork()
    if not pid:
        fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',32,100,0,0))
        os.execv(args[0],args+['--backend','netnewswire','--offline']+extra)
    wait(b'Content 0')
    for key,expect in steps:
        os.write(fd,key)
        wait(expect)
    os.write(fd,b'q')
    wait(b"\033[?1049l")
    assert os.waitpid(pid,0)[1]==0
    with open(path) as f:
        return json.load(f)
state=unread_run(['--read-only'],[(b'j',b'Content 1')])
assert not state['Pending']
state=unread_run([],[(b'j',b'Content 1'),(b'k',b'Content 0')])
assert [x['Seen'] for x in state['Items'][-3:]]==[True,True,False]
assert [(x['ID'],x['Op']) for x in state['Pending']]==[('0','read'),('1','read')]
print('Unread navigation, read-only and exact Mac read queue OK')

# Wheel browsing should not open intervening headlines.
state['Pending']=[]
state['Items']=[dict(state['Items'][0], ID=str(n), Title='Headline %02d'%n,
    Seen=False, Body='\n'.join('Text %02d line %02d'%(n,j) for j in range(60)))
    for n in range(15)]
with open(path,'w') as f:
    json.dump(state,f)
pid,fd=pty.fork()
if not pid:
    fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',32,100,0,0))
    os.execv(args[0],args+['--backend','netnewswire','--offline'])
def frame(key=b''):
    if key:
        os.write(fd,key)
    buf=b''
    while b'4 Starred' not in buf:
        assert select.select([fd],[],[],3)[0],buf[-300:]
        buf+=os.read(fd,65536)
    return buf
initial=frame()
assert b'14 unread' in initial and b'\033[?1006h' in initial
down=b'\033[<65;12;8M'
up=b'\033[<64;12;8M'
scrolled=frame(down)
assert b'Headline 07' in scrolled and b'Text 00 line 00' in scrolled
assert b'Headline 07' not in frame(up)
frame(down)
assert b'Text 02 line 00' in frame(b'\033[<0;12;8M')
assert b'Text 02 line 00' in frame(b'\033[<0;12;8m')
body=frame(b'\033[<65;60;8M')
assert b'Text 02 line 13' in body and b'Headline 07' in body
assert b'Text 02 line 13' not in frame(b'\033[<64;60;8M')
os.write(fd,b'q')
wait(b"\033[?1049l")
assert os.waitpid(pid,0)[1]==0
with open(path) as f:
    assert [x['ID'] for x in json.load(f)['Pending']]==['0','2']
print('Independent wheel, click, release and read queue OK')
