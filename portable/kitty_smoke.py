"""Offline Kitty transfer tests; run with pango-view installed."""
import os,pty,select,struct,termios,fcntl,tempfile,subprocess,json,hashlib,base64,re,zlib
root=tempfile.mkdtemp()
print(root,flush=True)
feed=root+'/feed.xml'
url='https://example.org/photo.png'
with open(feed,'w') as f:
    f.write('<rss><channel><title>Fast Company</title><item><title>Elizabeth Banks on why empathy is a leadership superpower</title><enclosure url="'+url+'" type="image/png"/><description>Body</description></item></channel></rss>')
args=['./nnw-portable','--store',root]
subprocess.run(args+['--add',feed],check=True)
os.mkdir(root+'/images')
def chunk(k,b):
    return struct.pack('!I',len(b))+k+b+struct.pack('!I',zlib.crc32(k+b))
png=b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('!2I5B',320,180,8,2,0,0,0))+chunk(b'IDAT',zlib.compress((b'\0'+b'\x20\xb0\x70'*320)*180))+chunk(b'IEND',b'')
open(root+'/images/'+hashlib.sha256(url.encode()).hexdigest()+'.png','wb').write(png)
fixture=open(root+"/state.json","rb").read()
def check(opts,n):
    with open(root+"/state.json","wb") as f:
        f.write(fixture)
    pid,fd=pty.fork()
    if not pid:
        os.environ.pop('TMUX',None)
        fcntl.ioctl(1,termios.TIOCSWINSZ,struct.pack('HHHH',64,191,0,0))
        os.execv(args[0],args+['--offline','--kitty']+opts)
    def frame(key=b''):
        if key:os.write(fd,key)
        b=b''
        while select.select([fd],[],[],.4 if b else 4)[0]:
            part=os.read(fd,65536)
            if not part:break
            b+=part
        assert b
        return b
    initial=frame()
    assert initial.count(b'a=T,')==n,initial[:120]
    assert ('\U0010eeee'.encode() in initial)==('--direct-kitty' not in opts)
    photos=[];data=b''
    for header,payload in re.findall(rb'\x1b_G([^;]+);([^\x1b]*)\x1b\\',initial):
        data+=payload
        if b'm=0' in header:photos.append(base64.b64decode(data));data=b''
    assert photos[-1]==png
    if n==2:open(root+'/headline.png','wb').write(photos[0])
    for key in [b's',b's']:
        b=frame(key)
        assert b'a=T,' not in b and b'a=d,' not in b
    assert frame(b'v').count(b'a=d,')==n
    assert frame(b'v').count(b'a=T,')==n
    os.write(fd,b'q')
    while select.select([fd],[],[],2)[0]:
        try:
            if not os.read(fd,65536):break
        except OSError:break
    assert os.waitpid(pid,0)[1]==0
    print(opts,n,'uploads, no status reuploads; toggle OK')
check(['--plain-title'],1)
check([],2)
check(['--direct-kitty'],2)
