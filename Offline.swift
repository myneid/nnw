import Foundation
import CryptoKit
import Darwin

let localRoot=FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Library/Application Support/nnw")
let forceOffline=args.contains("--offline")
let outbox=localRoot.appendingPathComponent("pending-v1.json")
func prepareStore() throws {
    _=umask(0o077)
    try FileManager.default.createDirectory(at:localRoot,withIntermediateDirectories:true,attributes:[.posixPermissions:0o700])
}
func running()->Bool {
    if forceOffline || demo {return false}
    let p=Process()
    p.executableURL=URL(fileURLWithPath:"/usr/bin/pgrep")
    p.arguments=["-x","-u",String(getuid()),"NetNewsWire"]
    p.standardOutput=FileHandle.nullDevice
    do {try p.run();p.waitUntilExit();return p.terminationStatus==0} catch {return false}
}
func pathFor(_ key:String,_ type:String)->URL {
    let digest=SHA256.hash(data:Data(key.utf8)).map{String(format:"%02x",$0)}.joined()
    return localRoot.appendingPathComponent(digest+"."+type)
}
extension Story {
    var identity:String {feed+"\0"+id+"\0"+title}
    var file:URL {pathFor(identity,"article")}
}
func localArticle(_ a:Story)throws->Data {
    let file=a.file
    if let data=try? Data(contentsOf:file),data.split(separator:10,maxSplits:2,omittingEmptySubsequences:false).count==3 {return data}
    guard !forceOffline else {throw Failure("Not saved yet · open NetNewsWire and press R")}
    let data=try call(["preview",a.feed,a.id,a.title])
    let parts=data.split(separator:10,maxSplits:2,omittingEmptySubsequences:false)
    guard parts.count==3 else {throw Failure("Invalid preview")}
    if !parts[2].isEmpty && !String(decoding:parts[2],as:UTF8.self).contains("(No article text in feed.)") {
        try data.write(to:file,options:.atomic)
    }
    return data
}
func localPhoto(_ url:URL,lookup:Bool,story:Story)throws->Photo {
    let file=pathFor((lookup ? "page:":"image:")+url.absoluteString,"png")
    if let data=try? Data(contentsOf:file),let image=Photo(data){return image}
    guard !forceOffline else{throw Failure("Image not cached")}
    let image=try fetchImage(url,lookup:lookup,story:story)
    if let data=Data(base64Encoded:image.encoded){try? data.write(to:file,options:.atomic)}
    return image
}
struct Intent:Codable {
    let story:Story, op:String, token:UUID
    var isRead:Bool {op=="read" || op=="unread"}
    var value:Bool {op=="read" || op=="star"}
    var key:String {story.identity+(isRead ? "\0read":"\0star")}
}
typealias Ledger=[String:Intent]
func locked<T>(_ name:String,_ work:() throws->T)throws->T {
    let fd=open(localRoot.appendingPathComponent(name).path,O_CREAT|O_RDWR|O_CLOEXEC,0o600)
    guard fd>=0 else{throw Failure("Cannot open offline lock")}
    defer{close(fd)}
    guard flock(fd,LOCK_EX)==0 else{throw Failure("Cannot lock offline queue")}
    return try work()
}
func ledger()throws->Ledger {
    do {return try JSONDecoder().decode(Ledger.self,from:Data(contentsOf:outbox))}
    catch let e as CocoaError where e.code == .fileReadNoSuchFile {return [:]}
    catch {throw Failure("Cannot read pending changes; original queue preserved")}
}
func amend(_ work:(inout Ledger)->Void)throws->Ledger {
    do {
        return try locked("queue.lock"){
            var q=try ledger();work(&q)
            try JSONEncoder().encode(q).write(to:outbox,options:.atomic)
            return q
        }
    } catch {throw Failure("Cannot save changes · check offline storage")}
}
func flush(_ batch:Ledger)throws->Ledger {
    try locked("replay.lock"){
        var errors=0
        for (key,intent) in batch {
            guard try ledger()[key]?.token==intent.token else{continue}
            let a=intent.story
            do {
                let reply=String(decoding:try call([intent.op,a.feed,a.id,a.title]),as:UTF8.self).trimmingCharacters(in:.whitespacesAndNewlines).lowercased().components(separatedBy:":")
                guard reply.count==2,Bool(reply[intent.isRead ? 0:1])==intent.value else{throw Failure("Not confirmed")}
                _=try amend { q in if q[key]?.token==intent.token {q[key]=nil} }
            } catch {
                errors+=1
                if errors>=3 || String(describing:error).contains("-1712") || String(describing:error).contains("Open NetNewsWire") {break}
            }
        }
        return try ledger()
    }
}
var queue=Ledger()
func overlay(){
    for i in stories.indices {
        let key=stories[i].identity
        if let a=queue[key+"\0read"] {stories[i].seen=a.value}
        if let a=queue[key+"\0star"] {stories[i].star=a.value}
    }
}
final class Replay:Operation,@unchecked Sendable {
    let batch:Ledger
    var result:Result<Ledger,Error>?
    init(_ q:Ledger){batch=q}
    override func main(){result=Result{try flush(batch)}}
}
let workers=OperationQueue()
var replay:Replay?
var online=false
var checkAt=Date.distantPast
var retryAt=Date.distantPast
var retryNeeded=false
func pump(){
    if demo || forceOffline {return}
    if let t=replay,t.isFinished {
        replay=nil
        do {
            queue=try ledger()
            retryNeeded=queue.contains{t.batch[$0.key]?.token==$0.value.token}
            if retryNeeded {note="Unconfirmed changes kept · R retries";retryAt=Date.distantFuture}
            else {note=queue.isEmpty ? "✓ NetNewsWire confirmed changes":"Changes queued"}
        } catch {note="Check offline queue";retryAt=Date.distantFuture}
    }
    if Date()>=checkAt {
        checkAt=Date().addingTimeInterval(5)
        let was=online
        online=running()
        if online && !was {retryAt = .distantPast}
        // Use the existing app check even while idle. Never launch the app or force a feed fetch.
        if online && (!was || Date() >= nextIndexSync) {updateIndex()}
        if !online {stale=true}
    }
    if online && !safe && replay==nil && !queue.isEmpty && Date()>=retryAt {
        let t=Replay(queue);replay=t;workers.addOperation(t)
    }
}
let filling=OperationQueue()
// A plain block operation cannot be cancelled once it starts, so prefetching used to keep
// hammering the AppleScript bridge through a refresh and stall whatever the reader asked for.
final class WarmJob:Operation,@unchecked Sendable {
    let list:[Story]
    init(_ list:[Story]){self.list=list}
    override func main(){
        var errors=0
        for a in list {
            if isCancelled {return}
            if FileManager.default.fileExists(atPath:a.file.path){continue}
            // Prefetch only while nothing the reader is waiting for needs the bridge.
            while !isCancelled && previews.operationCount>0 {Thread.sleep(forTimeInterval:0.2)}
            guard !isCancelled,errors<3,running() else{return}
            do {_=try localArticle(a)} catch {
                errors+=1
                if String(describing:error).contains("-1712"){return}
            }
        }
    }
}
func warmDisk(){
    guard !demo && !forceOffline && online else{return}
    filling.cancelAllOperations()
    filling.addOperation(WarmJob(Array(stories.filter{!$0.seen || $0.star}.reversed())))
}
func savedIndex()->IndexSnapshot? {
    for url in [indexURL,legacyIndex] {
        if let data=try? Data(contentsOf:url),let index=try? JSONDecoder().decode(IndexSnapshot.self,from:data),!index.sections.isEmpty {return index}
    }
    return nil
}
import AppKit
import ApplicationServices
let nnwBundle="com.ranchero.NetNewsWire-Evergreen"
func attr(_ obj:AXUIElement,_ key:String)->CFTypeRef? {
    var value:CFTypeRef?
    guard AXUIElementCopyAttributeValue(obj,key as CFString,&value) == .success else{return nil}
    return value
}
func children(_ obj:AXUIElement)->[AXUIElement] {
    (attr(obj,"AXChildren") as? [AXUIElement]) ?? []
}
func refreshItem()->AXUIElement? {
    guard let pid=NSRunningApplication.runningApplications(withBundleIdentifier:nnwBundle).first?.processIdentifier else{return nil}
    let app=AXUIElementCreateApplication(pid)
    AXUIElementSetMessagingTimeout(app,2)
    guard let bar=attr(app,"AXMenuBar"),CFGetTypeID(bar)==AXUIElementGetTypeID() else{return nil}
    for heading in children(bar as! AXUIElement) {
        guard let menu=children(heading).first else{continue}
        for item in children(menu) {
            if let title=attr(item,"AXTitle") as? String,["Refresh","Refresh All","Refresh All Feeds"].contains(title) {
                return item
            }
        }
    }
    return nil
}
func refreshFeeds() throws {
    guard !forceOffline && !demo else {throw Failure("Offline · no feed requests")}
    guard AXIsProcessTrusted() else {throw Failure("Refresh needs macOS Accessibility permission · R reloads local data")}
    if !running() {
        let p=Process()
        p.executableURL=URL(fileURLWithPath:"/usr/bin/open")
        p.arguments=["-g","-j","-b",nnwBundle]
        p.standardError=FileHandle.nullDevice
        try p.run();p.waitUntilExit()
        guard p.terminationStatus==0 else{throw Failure("Open NetNewsWire, then press r")}
    }
    var item:AXUIElement?
    for _ in 0..<20 {
        item=refreshItem()
        if item != nil {break}
        Thread.sleep(forTimeInterval:0.4)
    }
    guard let button=item else{throw Failure("Refresh menu unavailable · Cmd-R in NetNewsWire, then R here")}
    if attr(button,"AXEnabled") as? Bool == true {
        guard AXUIElementPerformAction(button,kAXPressAction as CFString) == .success else {throw Failure("NetNewsWire did not accept Refresh")}
    } else {throw Failure("Refresh unavailable or already running · R reloads local data")}
    Thread.sleep(forTimeInterval:3)
    for _ in 0..<30 {
        if attr(button,"AXEnabled") as? Bool != false {return}
        Thread.sleep(forTimeInterval:1)
    }
}
