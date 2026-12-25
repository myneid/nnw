import Foundation
import Darwin

struct Story:Codable {
    let feed:String, source:String, id:String, title:String
    var seen:Bool, star:Bool
    let age:Int
}
struct Section:Codable { let name:String, ids:Set<String> }
let args = Set(CommandLine.arguments.dropFirst())
let demo = args.contains("--demo"), safe = args.contains("--read-only")
let bridge = Bundle.main.executableURL!.resolvingSymlinksInPath().deletingLastPathComponent().appendingPathComponent("bridge.applescript").path
var stories=[Story](), sections=[Section](), rows=[Int]()
var pos=0, section=0, side=false, offset=0, scope=0
var note="", body="", query="", editing=false
let modes=["Unread","All","Starred"]
struct Failure:Error {let msg:String;init(_ s:String){msg=s}}
func call(_ a:[String]) throws -> Data {
    guard !forceOffline else{throw Failure("Offline mode")}
    let p=Process(), pipe=Pipe()
    p.executableURL=URL(fileURLWithPath:"/usr/bin/osascript")
    p.arguments=[bridge]+a
    p.standardOutput=pipe;p.standardError=pipe
    try p.run()
    let d=pipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    if p.terminationStatus != 0 {throw Failure(String(decoding:d,as:UTF8.self))}
    return d
}
struct IndexSnapshot:Codable {
    let time:Date
    var items:[Story]
    let sections:[Section]
}
let legacyIndex=FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Caches/nnw/headlines-v1.json")
let indexDir=localRoot
let indexURL=indexDir.appendingPathComponent("headlines-v1.json")
func saveIndex(){
    guard !demo else{return}
    do {
        try FileManager.default.createDirectory(at:indexDir,withIntermediateDirectories:true,attributes:[.posixPermissions:0o700])
        let index=IndexSnapshot(time:snapshot,items:stories,sections:sections)
        try JSONEncoder().encode(index).write(to:indexURL,options:.atomic)
    } catch {note="Could not save headline cache"}
}
final class IndexJob:Operation,@unchecked Sendable {
    var result:Result<Data,Error>?
    let feeds:Bool
    init(_ feeds:Bool){self.feeds=feeds}
    override func main(){
        result=Result {
            if feeds {try refreshFeeds()}
            return try call(["list"])
        }
    }
}
let indexQueue=OperationQueue()
var updating:IndexJob?
var changedDuringRefresh=Ledger()
var stale=false
var requestAfterIndex=false
var nextIndexSync=Date.distantPast
func updateIndex(_ feeds:Bool=false){
    if updating != nil || forceOffline {return}
    nextIndexSync=Date().addingTimeInterval(15 * 60)
    changedDuringRefresh=queue
    // Free the AppleScript bridge so the refresh is not stuck behind article prefetching.
    filling.cancelAllOperations()
    let task=IndexJob(feeds);updating=task;indexQueue.addOperation(task)
}
func load(_ raw:Data?=nil) throws {
    var items=[Story](), groups=[Section](), feeds=[Section]()
    if demo {
        groups=[Section(name:"▸ Technology",ids:["1"])]
        feeds=[Section(name:"Byte",ids:["1"]),Section(name:"Outside",ids:["2"])]
        for i in 1...40 {
            let f=feeds[(i-1)%2]
            items.append(Story(feed:f.ids.first!,source:f.name,id:String(i),title:"Sample story \(i)",seen:i%5==0,star:i%3==0,age:i))
        }
    } else {
        guard let data=try JSONSerialization.jsonObject(with:raw ?? call(["list"])) as? [[[Any]]],data.count==2 else {throw Failure("Invalid account response")}
        for g in data[0] {
            guard g.count==2,let name=g[0] as? String,let ids=g[1] as? [String] else {throw Failure("Invalid folder")}
            groups.append(Section(name:"▸ "+name,ids:Set(ids)))
        }
        for f in data[1] {
            guard f.count==3,let fid=f[0] as? String,let name=f[1] as? String,let batch=f[2] as? [[Any]] else {throw Failure("Invalid feed")}
            feeds.append(Section(name:name,ids:[fid]))
            for b in batch {
                guard b.count==5,let id=b[0] as? String,let t=b[1] as? String,let r=b[2] as? Bool,let s=b[3] as? Bool,let age=b[4] as? Int else {throw Failure("Invalid article")}
                items.append(Story(feed:fid,source:name,id:id,title:t,seen:r,star:s,age:age))
            }
        }
    }
    let groupsAndFeeds=[Section(name:"All feeds",ids:[])]+groups.sorted{$0.name<$1.name}+feeds.sorted{$0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending}
    for i in items.indices {
        let key=items[i].identity
        if let a=changedDuringRefresh[key+"\0read"] {items[i].seen=a.value}
        if let a=changedDuringRefresh[key+"\0star"] {items[i].star=a.value}
    }
    applyIndex(IndexSnapshot(time:Date(),items:items.sorted{$0.age<$1.age},sections:groupsAndFeeds))
    stale=false
    saveIndex();warmDisk()
}
func applyIndex(_ index:IndexSnapshot){
    let old=rows.indices.contains(pos) ? stories[rows[pos]]:nil
    let group=sections.indices.contains(section) ? sections[section]:nil
    let wasLoaded=rows.indices.contains(pos) && loaded==rows[pos]
    let previous=offset
    previews.cancelAllOperations();cache.removeAll();recent.removeAll()
    snapshot=index.time;stories=index.items;sections=index.sections;overlay()
    section=sections.firstIndex{$0.name==group?.name && $0.ids==group?.ids} ?? 0
    filter();failed=nil
    // Refresh must not move the cursor just because the preview marked this item read.
    if scope==0,let old=old,let i=stories.firstIndex(where:{$0.identity==old.identity}),
       stories[i].seen,(section==0 || sections[section].ids.contains(old.feed)),
       (query.isEmpty || (old.title+" "+old.source).localizedCaseInsensitiveContains(query)) {
        rows.insert(i,at:rows.firstIndex(where:{$0<i}) ?? rows.endIndex)
    }
    if let old=old,let j=rows.firstIndex(where:{stories[$0].id==old.id && stories[$0].feed==old.feed && stories[$0].title==old.title}) {
        pos=j
        if loaded != nil && wasLoaded {loaded=rows[j];offset=previous;warmNearby();return}
    }
    focus=false;loaded=nil;body="";job?.cancel();job=nil;remote=nil;photo=nil
}
func filter(){
    rows=stories.indices.filter { i in
        let a=stories[i]
        return (section==0 || sections[section].ids.contains(a.feed)) &&
        (scope==1 || (scope==0 ? !a.seen : a.star)) &&
        (query.isEmpty || (a.title+" "+a.source).localizedCaseInsensitiveContains(query))
    }
    if scope == 0 { rows.reverse() }
    pos=0;offset=0
}
func clean(_ s:String)->String {
    s.components(separatedBy:.controlCharacters).joined(separator:" ")
}
func change(_ i:Int,_ op:String)throws {
    if safe {throw Failure("Read-only mode")}
    let a=stories[i]
    let intent=Intent(story:a,op:op,token:UUID())
    if !demo {
        queue=try amend{$0[intent.key]=intent}
        if updating != nil {changedDuringRefresh[intent.key]=intent}
        retryAt=Date().addingTimeInterval(0.25)
    }
    if intent.isRead {stories[i].seen=intent.value} else {stories[i].star=intent.value}
    if !demo {saveIndex()}
    note=demo ? "✓ "+op : op+" · saved locally"

}
var focus=false, loaded:Int?, failed:Int?, photo:Photo?, remote:URL?, kitty=Kitty()
var useBlocks=args.contains("--blocks") || (demo && !args.contains("--kitty"))
var blocksPainted=false
var lastSize=(0,0)
var readable=false, lookup=false
var images=[(URL,Photo)]()
let previews=OperationQueue()
previews.maxConcurrentOperationCount=1
final class Preview: Operation, @unchecked Sendable {
    let story:Story
    var result:Result<Data,Error>?
    init(_ a:Story){story=a}
    override func main(){
        if !isCancelled {
            result=Result {try localArticle(story)}
        }
    }
}
var cache=[Int:Preview](),recent=[Int]()
func preview(_ index:Int, priority:Bool)->Preview {
    let task=cache[index] ?? Preview(stories[index])
    task.queuePriority=priority ? .veryHigh:.low
    if cache[index]==nil {cache[index]=task;previews.addOperation(task)}
    recent.removeAll{$0==index};recent.append(index)
    if recent.count>24 {cache.removeValue(forKey:recent.removeFirst())?.cancel()}
    return task
}
func warmNearby(){
    guard !demo else{return}
    let nearby=[pos+1,pos-1,pos+2].filter{rows.indices.contains($0)}.map{rows[$0]}
    for key in Array(cache.keys) where key != loaded && !nearby.contains(key) {
        if let task=cache[key],!task.isFinished && !task.isExecuting {
            task.cancel();cache[key]=nil;recent.removeAll{$0==key}
        }
    }
    for i in nearby {_=preview(i,priority:false)}
}
// Thrown when a preview is still in flight. Never block the key loop on NetNewsWire:
// the main loop opens the article as soon as its preview lands.
struct Pending:Error {}
func articleData(_ i:Int)throws->Data {
    let task=preview(i,priority:true)
    guard task.isFinished else {throw Pending()}
    guard let result=task.result else{throw Failure("Preview cancelled")}
    do {return try result.get()} catch {cache[i]=nil;throw Failure(String(describing:error))}
}
let downloads=OperationQueue()
downloads.maxConcurrentOperationCount=2
final class ImageJob: Operation, @unchecked Sendable {
    let url:URL, lookup:Bool, story:Story
    private(set) var result:Photo?
    init(_ url:URL,_ lookup:Bool,_ story:Story){self.story=story;self.url=url;self.lookup=lookup}
    override func main(){
        if !isCancelled {result=try? localPhoto(url,lookup:lookup,story:story)}
    }
}
var job:ImageJob?
func requestPhoto(){
    guard let url=remote,photo==nil,job==nil else{return}
    guard let i=loaded,stories.indices.contains(i) else{return}
    let task=ImageJob(url,lookup,stories[i])
    job=task
    downloads.addOperation(task)
}
func openStory(_ mark:Bool=false) throws {
    guard rows.indices.contains(pos) else{return}
    let i=rows[pos],a=stories[i]
    if loaded != i {
        let raw=demo ? "Demo\n\n"+String(repeating:"<p>Sample text &amp; keyboard navigation.</p>",count:50) : String(decoding:try articleData(i),as:UTF8.self)
        let split=raw.split(separator:"\n",maxSplits:2,omittingEmptySubsequences:false)
        guard split.count==3 else {throw Failure("No article returned")}
        let html=String(split[2])
        let ptr=renderText(html)!
        defer{free(ptr)}
        let text=String(cString:ptr)
        body=text+"\n"+split[0]
        readable = !text.trimmingCharacters(in:.whitespacesAndNewlines).isEmpty && !text.contains("(No article text in feed.)")
        job?.cancel();job=nil;remote=nil;photo=nil;lookup=false
        if !args.contains("--no-images") {
            if demo {photo=Photo.sample()}
            var src=String(split[1])
            if src.isEmpty,let image=firstImage(html){src=String(cString:image);free(image)}
            if src.hasPrefix("data:image/"),let comma=src.firstIndex(of:","),src.count<8_000_000,
               let bytes=Data(base64Encoded:String(src[src.index(after:comma)...])) {photo=Photo(bytes)}
            else if !src.isEmpty,let url=URL(string:src,relativeTo:URL(string:String(split[0])))?.absoluteURL,
                    url.scheme?.lowercased()=="https",url.host != nil {remote=url}
        }
        if photo==nil && remote==nil && !args.contains("--no-images") && !demo,
           let page=URL(string:String(split[0])),page.scheme?.lowercased()=="https",page.host != nil {
            remote=page;lookup=true
        }
        if let cached=images.first(where:{$0.0==remote}) {photo=cached.1}
        loaded=i;offset=0;warmNearby()
    }
    if mark {
        focus=true
        requestPhoto()
        if !safe && !a.seen && readable {try change(i,"read")}

    }
}
func crop(_ s:String,_ w:Int)->String {
    var room=w,out=""
    for c in clean(s) {
        room -= max(1,c.unicodeScalars.map{Int(wcwidth(Int32($0.value)))}.max() ?? 1)
        if room<0 {break};out.append(c)
    }
    return out
}
func draw(_ y:Int,_ s:String,_ c:Int=0,_ x:Int=1,_ maxW:Int?=nil){
    lineUI(Int32(y),Int32(x),crop(s,maxW ?? Int(widthUI())-x-1),Int32(c))
}
func wrap(_ text:String,_ width:Int)->[String] {
    var lines=[String]()
    for p in text.components(separatedBy:.newlines) {
        var line=""
        for word in p.split(whereSeparator:{$0.isWhitespace}) {
            let next=line.isEmpty ? String(word) : line+" "+word
            if crop(next,width)==next {line=next;continue}
            if !line.isEmpty {lines.append(line)}
            line=String(word)
            while line.count>width/2 {
                let part=crop(line,width)
                if part==line || part.isEmpty {break}
                lines.append(part);line.removeFirst(part.count)
            }
        }
        if !line.isEmpty || lines.last != "" {lines.append(line)}
    }
    return lines
}
var snapshot=Date()
let clockLabel:DateFormatter = {
    let f=DateFormatter(); f.dateFormat="h:mm a"; return f
}()
let dayLabel:DateFormatter = {
    let f=DateFormatter(); f.dateFormat="MMM d"; return f
}()
func cells(_ text:String)->Int {
    clean(text).reduce(0){$0+max(1,$1.unicodeScalars.map{Int(wcwidth(Int32($0.value)))}.max() ?? 1)}
}
func centered(_ y:Int,_ text:String,_ color:Int,_ x:Int,_ width:Int){
    let t=crop(text,width)
    draw(y,t,color,x+(width-cells(t))/2,width)
}
func strideUI(_ height:Int)->Int {height>=28 ? 4 : (height>=11 ? 3:2)}
var wrapped:(String,Int,[String])?
func bodyLines(_ width:Int)->[String] {
    if let w=wrapped,w.1==width,w.0==body {return w.2}
    let lines=wrap(body,width)
    wrapped=(body,width,lines)
    return lines
}
var titleKitty=Kitty()
var titleCache:(String,Int,(Photo,Int)?)?
var imageRows=0
func view(){
    imageRows=0
    erase()
    let w=Int(widthUI()),h=Int(heightUI()),n=h-4
    let resized=lastSize != (w,h)
    lastSize=(w,h)
    guard w>=30,h>=7 else {
        titleKitty.clear();kitty.clear();clearok(stdscr,true)
        draw(0,"Resize terminal · q quit");refresh();return}
    let tag=demo ? "DEMO" : (safe ? "READ ONLY" : "iCloud")

    let wide=w>=72, left=wide ? min(48,max(29,w/4)) : (focus ? 0:w)
    let measure=min(76,w-left-4),right=left+1+(w-left-1-measure)/2
    var banner:(Photo,Int)?
    var placement:(Int,Int,Int,Int)?
    if side {
        draw(1,"Feeds and folders",3)
        let base=min(max(0,section-(n-1)/2),max(0,sections.count-n))
        for (j,g) in sections.dropFirst(base).prefix(n).enumerated(){
            draw(j+2,(j+base==section ? "› " : "  ")+g.name,j+base==section ? 2:0)
        }
    } else {
        if left>0 {
            let label=section==0 ? (scope==0 ? "All Unread":scope==1 ? "All Articles":"Starred") : sections[section].name
            centered(0,label,6,1,left-2)
            let remaining=rows.filter{!stories[$0].seen}.count
            let mode=demo ? "" : (!online ? " offline":(updating != nil ? " syncing":(stale ? " cached":"")))
            let badge=queue.isEmpty ? "" : " · "+String(queue.count)+" queued"
            centered(1,"\(remaining) unread"+badge+mode,4,1,left-2)
            // Hold the cursor near the middle and stop scrolling once the last story is on screen.
            let step=strideUI(h),count=max(1,n/step)
            let base=min(max(0,pos-(count-1)/2),max(0,rows.count-count))
            if rows.isEmpty {draw(2,updating != nil ? "Loading NetNewsWire…":"No matches · a for all",3)}
            for (j,i) in rows.dropFirst(base).prefix(count).enumerated(){
                let a=stories[i],selected=j+base==pos,y=2+j*step
                let fg=selected ? 2:(a.seen ? 0:6),meta=selected ? 7:4
                let x=left>=34 ? 6:3, width=left-x-1
                if selected {
                    for r in 0..<min(step,3) {draw(y+r,String(repeating:" ",count:left),2,0,left)}
                }
                let date=snapshot.addingTimeInterval(-Double(a.age))
                let stamp=(Calendar.current.isDateInToday(date) ? clockLabel:dayLabel).string(from:date)
                draw(y,a.seen ? " ":"●",selected ? 2:1,0)
                if x==6 {
                    let initials=a.source.split(separator:" ").prefix(2).compactMap{$0.first}.map{String($0)}.joined().uppercased()
                    centered(y+1,initials,selected ? 7:1,2,3)
                }
                draw(y,(a.star ? "★ ":"")+a.source,meta,x,width-stamp.count-1)
                draw(y,stamp,meta,left-stamp.count-1)
                let headline=wrap(clean(a.title),width)
                for (r,t) in headline.prefix(min(2,step-1)).enumerated(){
                    let more=r==min(2,step-1)-1 && headline.count>r+1
                    draw(y+1+r,more ? crop(t,width-1)+"…":t,fg,x,width)
                }
                if step==4 {draw(y+3,String(repeating:"─",count:width),5,x)}
            }
        }
        if wide {for y in 0..<(h-2) {draw(y,"│",5,left)}}
        if left<w && !rows.isEmpty {
            let i=rows[pos],a=stories[i]
            let capacity=h-3
            var lines=wrap(a.title,measure)
            if offset==0 && !useBlocks && !args.contains("--no-images") && !args.contains("--plain-title") && measure>=38 && capacity>=14 {
                if titleCache?.0 != a.title || titleCache?.1 != measure {
                    titleCache=(a.title,measure,Photo.headline(clean(a.title),columns:measure))
                }
                if let large=titleCache?.2,large.1<=capacity/3 {
                    banner=large
                    imageRows=max(0,large.1-lines.count)
                    lines=Array(repeating:"",count:large.1)
                }
            }
            let titleLines=lines.count
            lines.append((a.star ? "★ " : "")+a.source)
            lines.append(String(repeating:"─",count:measure))
            if loaded==i {
                if let image=photo,offset==0,capacity-lines.count>=5 {
                    let height=min(Kitty.marks.count,capacity-lines.count-3,max(1,Int((Double(measure)/(2*image.aspect)).rounded())))
                    let cols=min(Kitty.marks.count,measure,max(1,Int(Double(height)*image.aspect*2)))
                    imageRows+=height
                    placement=(right+(measure-cols)/2,1+lines.count,cols,height)
                    lines+=Array(repeating:"",count:height)
                } else if remote != nil && photo==nil {lines.append(job == nil ? "Image unavailable · i retry":"Loading image…")}
                lines+=[""]+bodyLines(measure)
            } else {lines.append(failed==i ? "Not cached · open NetNewsWire and press R":"Loading…")}
            offset=min(offset,max(photo != nil && offset>0 ? 1:0,lines.count-capacity))
            for (j,l) in lines.dropFirst(offset).prefix(capacity).enumerated(){
                let r=j+offset
                if r<=titleLines+1 {centered(j+1,l,r<titleLines ? 6:(r==titleLines ? 1:5),right,measure)}
                else {draw(j+1,l,0,right,measure)}
            }
        }
    }
    if placement != nil && !editing && note.isEmpty {
        note=useBlocks ? "RGB blocks · v for Kitty" : (kitty.virtual ? "Kitty cells · v for RGB blocks":"Kitty direct · v for RGB blocks")
    }
    draw(h-2,editing ? "/"+query+"_" : (note.isEmpty ? "\(rows.isEmpty ? 0:pos+1)/\(rows.count)  "+tag+"  "+query : note),note.isEmpty ? 4:3)
    draw(h-1,side ? "j/k select   Enter choose   Tab back   r refresh   q quit" : (focus ? "r refresh  h back  j/k scroll  Space/b page  i image  n next  m read  s star  q quit" : "r refresh  j/k move  Enter focus  i image  Tab feeds  / find  m read  s star  q quit"),4)
    let title=banner.map { Kitty.Placement($0.0,right,1,measure,$0.1) }
    var picture:Kitty.Placement?
    if !useBlocks, let (x,y,c,r)=placement, let photo {
        picture=Kitty.Placement(photo,x,y,c,r)
    }
    // Curses cannot see the placeholder cells we wrote behind its back.
    // Erase stale cells, but keep unchanged PNGs resident in the terminal.
    var repaint=resized || blocksPainted
    if resized || !titleKitty.matches(title) {
        if titleKitty.shown != nil {repaint=true}
        titleKitty.clear()
    }
    if resized || !kitty.matches(picture) {
        if kitty.shown != nil {repaint=true}
        kitty.clear()
    }
    if repaint {clearok(stdscr,true)}
    refresh()
    titleKitty.display(title,repaint:repaint)
    kitty.display(picture,repaint:repaint)
    blocksPainted=false
    if useBlocks, let (x,y,c,r)=placement, let photo {
        photo.blocks(x:x,y:y,cols:c,rows:r)
        blocksPainted=true
    }
}
func loop() throws {
    _=umask(0o077)
    startUI();defer{titleKitty.clear();kitty.clear();endwin()}
    draw(0,"Loading NetNewsWire…",1);refresh()
    if demo {try load()} else {
        if let index=savedIndex() {
            applyIndex(index);stale=true
        } else {sections=[Section(name:"All feeds",ids:[])]}
        pump()
    }
    var highlighted:String?,handled=false,wantOpen:String?
    if demo && widthUI()<72 {try openStory();focus=true}
    while true {
        pump()
        if let task=updating,task.isFinished,let result=task.result {
            updating=nil
            let previous=Set(stories.map{$0.feed+"\0"+$0.id})
            do {
                try load(result.get())
                let added=stories.filter{!previous.contains($0.feed+"\0"+$0.id)}.count
                if task.feeds {note="Refresh requested · "+String(added)+" new in NetNewsWire";online=true}
                else if !previous.isEmpty {note="Reloaded · "+String(added)+" new"}
            } catch {
                stale=true;note="Refresh failed · R retry · "+((error as? Failure)?.msg ?? error.localizedDescription)
            }
            changedDuringRefresh.removeAll()
            if requestAfterIndex {requestAfterIndex=false;updateIndex(true);note="Refreshing feeds…"}
        }
        let current=rows.indices.contains(pos) ? rows[pos]:nil
        let identity=current.map{stories[$0].identity}
        if highlighted != identity {highlighted=identity;handled=false}
        if current != loaded {offset=0}
        if current != failed {failed=nil}
        if let task=job,task.isFinished {
            job=nil
            if task.url==remote,let value=task.result {photo=value;images.insert((task.url,value),at:0);if images.count>12 {images.removeLast()}}
        }
        var pending:Preview?
        if !side && !editing,let i=current,i != loaded,failed==nil,widthUI()>=72 || wantOpen != nil {
            if !demo {pending=preview(i,priority:true)}
            if demo || pending?.isFinished==true {
                pending=nil
                let mark=wantOpen==stories[i].identity
                do {try openStory(mark);if mark {wantOpen=nil};requestPhoto()}
                catch is Pending {}
                // Only the fetch means "not cached"; a failed read-marking must not hide the body.
                catch {if loaded != i {failed=i};wantOpen=nil;note=(error as? Failure)?.msg ?? error.localizedDescription}
            }
        }
        if !handled && !safe && !side && !editing && widthUI()>=72 && heightUI()>=7,
           let i=current,loaded==i,readable {
            handled=true
            if !stories[i].seen {
                do {try change(i,"read")} catch {note=(error as? Failure)?.msg ?? error.localizedDescription}
            }
        }
        view()
        let busy=pending != nil || job != nil || updating != nil || replay != nil
        waitUI(busy ? 25 : 200)
        var key=Int(keyUI())
        while key<0 {
            if updating?.isFinished==true || pending?.isFinished==true || job?.isFinished==true || replay?.isFinished==true {break}
            if !demo && !forceOffline && (Date()>=checkAt || (!safe && online && replay==nil && !queue.isEmpty && Date()>=retryAt)) {
                let was=online
                pump()
                if was != online || replay != nil || updating != nil {break}
            }
            key=Int(keyUI())
        }
        if key<0 {continue}
        if key>255 {continue}
        let k=String(UnicodeScalar(key)!)
        note=""
        // Any keystroke retires an earlier open request; the handlers below re-arm it when needed.
        wantOpen=nil
        if editing {
            switch key {case 10,13:editing=false;case 27:query="";editing=false;case 127,8:if !query.isEmpty {query.removeLast()};case 32...126:query+=k;default:break}
            filter();continue
        }
        if k=="q" || key==3 {break}
        let page=max(1,Int(heightUI())-5)
        do {
            if k=="r" || k=="R" {
                if demo {note="Demo · no live feeds";continue}
                if forceOffline {note="Offline · restart without --offline to refresh";continue}
                if k=="r" {
                    if let active=updating {
                        requestAfterIndex = !active.feeds
                        note=active.feeds ? "Already refreshing feeds…":"Feed refresh queued…"
                    } else {updateIndex(true);note="Refreshing feeds…"}
                } else {
                    checkAt = .distantPast;retryAt = .distantPast;pump()
                    if online {updateIndex();note="Reloading local stories…"}
                    else {note="NetNewsWire closed · r opens and refreshes"}
                }
                continue
            }
            if side {
                if k=="j" {section=min(section+1,sections.count-1)}
                if k=="k" {section=max(section-1,0)}
                if [9,10,13,27].contains(key) || k=="l" {side=false}
                filter();continue
            }
            if k=="v" {useBlocks.toggle();offset=0;continue}
            if k=="i",current != nil {
                try openStory()
                if widthUI()<72 {focus=true}
                offset=0
                if remote != nil {requestPhoto()}
                else if photo==nil {note="No supported image"}
                continue
            }
            if (k=="m" || k=="s"),let i=current {
                let a=stories[i]
                if k=="m" {handled=true}
                try change(i,k=="m" ? (a.seen ? "unread":"read") : (a.star ? "unstar":"star"))
                continue
            }
            if k=="n" {
                if let next=rows.indices.first(where:{$0>pos && !stories[rows[$0]].seen}) {
                    pos=next;offset=0;try openStory(true)
                } else {note="No more unread stories here"}
                continue
            }
            if k=="\t" {side=true;focus=false;continue}
            if focus {
                switch k {case "h","\u{1b}":focus=false;case "j":offset+=1;case "k":offset=max(0,offset-1);case " ":offset+=max(1,page-imageRows);case "b":offset=max(0,offset-page);case "\n","\r":try openStory(true);default:break}
                continue
            }
            switch k {
            case "j"," ":pos=min(max(0,rows.count-1),pos+(k=="j" ? 1:max(1,(page+1)/strideUI(page+5))))
            case "k","b":pos=max(0,pos-(k=="k" ? 1:max(1,(page+1)/strideUI(page+5))))
            case "g":pos=0
            case "G":pos=max(0,rows.count-1)
            case "l","\n","\r":try openStory(true)
            case "a","u","*":scope=k=="a" ? 1:(k=="u" ? 0:2);filter()
            case "/":editing=true;query="";filter()
            case "\u{1b}":query="";filter()

            default:break
            }
        } catch is Pending {
            wantOpen=rows.indices.contains(pos) ? stories[rows[pos]].identity : nil
            note="Loading article…"
        } catch let e as Failure {note=e.msg}
    }
}

do {
    if !demo && !args.contains("--help") {
        try prepareStore();queue=try ledger()
        filling.maxConcurrentOperationCount=1
    }
    if args.contains("--help"){print("nnw [--offline | --prepare | --cache-all | --status] [--demo | --read-only] · r refresh feeds · R reload local · preview marks read · Enter focuses · automatic HTTPS preview images · --plain-title for text headlines · --no-images disables · i retry · v Kitty/RGB · Tab feeds · / search · m read · s star · q quit")}
    else if !demo && (args.contains("--prepare") || args.contains("--cache-all") || args.contains("--status")) {
        guard let index=savedIndex() else {throw Failure("Start nnw once with NetNewsWire running to load headlines")}
        applyIndex(index)
        if !FileManager.default.fileExists(atPath:indexURL.path){saveIndex()}
        let targets=stories.filter{args.contains("--cache-all") || !$0.seen || $0.star}
        let prepare=args.contains("--prepare") || args.contains("--cache-all")
        var saved=0,errors=0
        for a in targets.reversed() {
            if prepare && !forceOffline && errors<3 && !FileManager.default.fileExists(atPath:a.file.path) {
                do {_=try localArticle(a)} catch {errors+=1;if String(describing:error).contains("-1712"){errors=3}}
            }
            if FileManager.default.fileExists(atPath:a.file.path){saved+=1}
        }
        print(saved,"of",targets.count,args.contains("--cache-all") ? "articles saved":"unread/starred articles saved","·",queue.count,"queued")
        if prepare && saved<targets.count {exit(2)}
    }
    else if args.contains("--check") {
        try load()
        print(sections.count-1,"feeds/folders,",stories.count,"articles")
        if safe && !rows.isEmpty {try openStory();print("Body characters:",body.count)}
    } else if isatty(0)==1 && isatty(1)==1 {try loop()}
    else {throw Failure("Run nnw in an interactive terminal.")}
} catch {print(clean((error as? Failure)?.msg ?? error.localizedDescription));exit(1)}
