import subprocess as s,time,os,re
def tm(*a):return s.check_output(['tmux','-L','highlight'+str(os.getpid()),*a]).decode()
def check(expected,key=None):
 if key:tm('send-keys',key)
 for _ in range(25):
  f=tm('capture-pane','-p')
  if re.search(r'\b'+str(expected)+r' unread',f):return
  time.sleep(.04)
 raise AssertionError((expected,f[:200]))
for safe in [False,True]:
 tm('new-session','-d','-x','140','-y','40','./nnw --demo --no-images'+(' --read-only' if safe else ''))
 try:
  if safe:check(32);check(32,'j');time.sleep(.15);check(32)
  else:
   check(31);check(30,'j');check(29,'Down');check(30,'m');check(30,'v');time.sleep(.15);check(30);check(30,'k');check(29,'j')
  print('PASS', 'read-only' if safe else 'first preview, j, arrow, m, redraw, revisit')
 finally:tm('send-keys','q');time.sleep(.25)
