import Foundation
import ImageIO
import CoreGraphics

struct Photo {
    let pixels:CGImage
    let encoded:String
    let aspect:Double
    init?(_ bytes:Data) {
        guard bytes.count<=6_000_000,
              let src=CGImageSourceCreateWithData(bytes as CFData,nil),
              let type=CGImageSourceGetType(src) as String?,
              ["public.png","public.jpeg","public.heic","org.webmproject.webp","com.compuserve.gif"].contains(type),
              let cg=CGImageSourceCreateThumbnailAtIndex(src,0,[
                kCGImageSourceCreateThumbnailFromImageAlways:true,
                kCGImageSourceCreateThumbnailWithTransform:true,
                kCGImageSourceThumbnailMaxPixelSize:640] as CFDictionary),
              cg.width>1,cg.height>1 else{return nil}
        self.init(cg)
    }
    init?(_ cg:CGImage){
        pixels=cg
        let png=NSMutableData()
        guard let out=CGImageDestinationCreateWithData(png,"public.png" as CFString,1,nil) else{return nil}
        CGImageDestinationAddImage(out,cg,nil)
        guard CGImageDestinationFinalize(out) else{return nil}
        encoded=png.base64EncodedString(options:[])
        aspect=Double(cg.width)/Double(cg.height)
    }
    static func sample()->Photo? {
        guard let ctx=CGContext(data:nil,width:480,height:160,bitsPerComponent:8,bytesPerRow:0,space:CGColorSpaceCreateDeviceRGB(),bitmapInfo:CGImageAlphaInfo.noneSkipLast.rawValue) else{return nil}
        for x in 0..<480 {
            ctx.setFillColor(red:0.05,green:0.25+CGFloat(x)/850,blue:0.62,alpha:1)
            ctx.fill(CGRect(x:x,y:0,width:1,height:160))
        }
        ctx.setFillColor(red:1,green:0.8,blue:0.32,alpha:1)
        ctx.fillEllipse(in:CGRect(x:316,y:64,width:70,height:70))
        ctx.setFillColor(red:0.04,green:0.12,blue:0.22,alpha:1)
        ctx.move(to:.zero)
        for (x,y) in [(112,120),(204,32),(260,84),(420,18),(480,54),(480,0)] {ctx.addLine(to:CGPoint(x:x,y:y))}
        ctx.fillPath()
        return ctx.makeImage().flatMap(Photo.init)
    }
}
func articleImage(_ page:URL,_ html:String)throws ->URL {
    guard let src=leadImage(html) else {throw Failure("No lead image in publisher metadata")}
    defer {free(src)}
    guard let url=URL(string:String(cString:src).trimmingCharacters(in:.whitespacesAndNewlines),relativeTo:page)?.absoluteURL, url.scheme?.lowercased()=="https" else {throw Failure("No HTTPS image")}
    return url
}
func download(_ url:URL)throws ->Data {
    guard url.scheme?.lowercased()=="https",url.host != nil,url.user==nil,url.password==nil else{throw Failure("Only HTTPS images supported")}
    guard let host=url.host, !host.contains(":"), host.contains("."), !host.hasSuffix(".local"),url.port==nil || url.port==443 else {throw Failure("Unsupported image host")}
    let p=Process(),pipe=Pipe()
    p.executableURL=URL(fileURLWithPath:"/usr/bin/curl")
    p.arguments=["-q","-fs","--globoff","--proto","=https","--max-time","5","--max-filesize","6000000","--",url.absoluteString]
    p.standardOutput=pipe;p.standardError=FileHandle.nullDevice
    try p.run()
    var data=Data()
    while true {
        let part=pipe.fileHandleForReading.availableData
        if part.isEmpty {break}
        data.append(part)
        if data.count>6_000_000 {pipe.fileHandleForReading.closeFile();p.terminate();break}
    }
    p.waitUntilExit()
    guard p.terminationStatus==0 else{throw Failure("Publisher unavailable · curl "+String(p.terminationStatus))}
    return data
}
func fetchImage(_ url:URL,lookup:Bool,story:Story)throws ->Photo {
    if lookup,let image=FeedImages.lookup(story,page:url),let bytes=try? download(image),let photo=Photo(bytes){return photo}
    let source=lookup ? try articleImage(url,String(decoding:try download(url),as:UTF8.self)) : url
    guard let photo=Photo(try download(source)) else{throw Failure("Image unavailable or unsupported")}
    return photo
}
struct Kitty {
    let id=Int.random(in:1...16777215)
    let mux=ProcessInfo.processInfo.environment["TMUX"] != nil
    let virtual = !CommandLine.arguments.contains("--direct-kitty")
    static let marks = "305 30d 30e 310 312 33d 33e 33f 346 34a 34b 34c 350 351 352 357 35b 363 364 365 366 367 368 369 36a 36b 36c 36d 36e 36f 483 484 485 486 487 592 593 594 595 597 598 599 59c 59d 59e 59f 5a0 5a1 5a8 5a9 5ab 5ac 5af 5c4 610 611 612 613 614 615 616 617 657 658 659 65a 65b 65d 65e 6d6 6d7 6d8 6d9 6da 6db 6dc 6df 6e0 6e1 6e2 6e4 6e7 6e8 6eb 6ec 730 732 733 735 736 73a 73d 73f 740 741 743 745 747 749 74a".split(separator:" ").map{ UnicodeScalar(Int($0,radix:16)!)! }
    struct Placement {
        let photo: Photo
        let x, y, cols, rows: Int
        init(_ photo:Photo,_ x:Int,_ y:Int,_ cols:Int,_ rows:Int) {
            self.photo=photo; self.x=x; self.y=y; self.cols=cols; self.rows=rows
        }
    }
    private(set) var shown: Placement?
    func matches(_ next:Placement?) -> Bool {
        guard let old=shown, let next else {return shown == nil && next == nil}
        return old.photo.pixels === next.photo.pixels &&
            (old.x,old.y,old.cols,old.rows) == (next.x,next.y,next.cols,next.rows)
    }
    func emit(_ data:String){FileHandle.standardOutput.write(Data(data.utf8))}
    func packet(_ s:String){
        let esc="\u{1b}",end=esc+"\\"
        let msg=esc+"_G"+s+end
        emit(mux ? esc+"Ptmux;"+msg.replacingOccurrences(of:esc,with:esc+esc)+end : msg)
    }
    mutating func clear(){
        if shown != nil {packet("a=d,d=I,i=\(id),q=2;");shown=nil}
    }
    mutating func display(_ next:Placement?, repaint:Bool){
        guard let next, shown == nil || (virtual && repaint) else {return}
        let (x,y,cols,rows)=(next.x,next.y,next.cols,next.rows)
        emit("\u{1b}7\u{1b}[\(y+1);\(x+1)H")
        var data=shown == nil ? next.photo.encoded[...] : ""[...],first=true
        while !data.isEmpty {
            let chunk=data.prefix(4096)
            data=data.dropFirst(chunk.count)
            let prefix=first ? "a=T,\(virtual ? "U=1," : "")f=100,i=\(id),c=\(cols),r=\(rows),C=1," : ""
            packet(prefix+(first ? "q=2,m=":"m=")+(data.isEmpty ? "0;":"1;")+chunk)
            first=false
        }
        if virtual {
            var cells="\u{1b}[38;2;\(id>>16);\((id>>8)&255);\(id&255)m"
            for row in 0..<rows {
                cells+="\u{1b}[\(y+row+1);\(x+1)H"
                for col in 0..<cols {
                    cells+="\u{10EEEE}"
                    cells.unicodeScalars.append(Self.marks[row])
                    cells.unicodeScalars.append(Self.marks[col])
                }
            }
            emit(cells+"\u{1b}[39m")
        }
        emit("\u{1b}8");shown=next
    }
}

extension Photo {
    func blocks(x:Int,y:Int,cols:Int,rows:Int) {
        let stride=cols*4
        guard let ctx=CGContext(data:nil,width:cols,height:rows*2,bitsPerComponent:8,bytesPerRow:stride,space:CGColorSpaceCreateDeviceRGB(),bitmapInfo:CGImageAlphaInfo.premultipliedLast.rawValue | CGBitmapInfo.byteOrder32Big.rawValue),
              let buf=ctx.data?.assumingMemoryBound(to:UInt8.self) else{return}
        ctx.interpolationQuality = .high
        ctx.draw(pixels,in:CGRect(x:0,y:0,width:cols,height:rows*2))
        var out="\u{1b}7"
        for r in 0..<rows {
            out+="\u{1b}[\(y+r+1);\(x+1)H"
            for c in 0..<cols {
                let i=2*r*stride+c*4,j=i+stride
                out+="\u{1b}[38;2;\(buf[i]);\(buf[i+1]);\(buf[i+2]);48;2;\(buf[j]);\(buf[j+1]);\(buf[j+2])m▀"
            }
        }
        FileHandle.standardOutput.write(Data((out+"\u{1b}[0m\u{1b}8").utf8))
    }
}

import CoreText

// Render at twice the usual display resolution for crisp Retina text.
extension Photo {
    static func headline(_ title:String, columns:Int) -> (Photo,Int)? {
        guard !title.isEmpty,title.count<600 else{return nil}
        let width=columns*20
        let font=CTFontCreateWithName("HelveticaNeue-Bold" as CFString,54,nil)
        let attrs:[NSAttributedString.Key:Any]=[
            .init(kCTFontAttributeName as String):font,
            .init(kCTForegroundColorAttributeName as String):CGColor(gray:1,alpha:1)]
        let string=NSAttributedString(string:title,attributes:attrs)
        let setter=CTTypesetterCreateWithAttributedString(string)
        var lines=[CTLine](),start=0
        while start<string.length {
            let count=CTTypesetterSuggestLineBreak(setter,start,Double(width-24))
            guard count>0,lines.count<4 else{return nil}
            lines.append(CTTypesetterCreateLine(setter,CFRange(location:start,length:count)))
            start+=count
        }
        let rows=(lines.count*66+39)/40
        let height=rows*40
        guard let ctx=CGContext(data:nil,width:width,height:height,bitsPerComponent:8,bytesPerRow:0,space:CGColorSpaceCreateDeviceRGB(),bitmapInfo:CGImageAlphaInfo.premultipliedLast.rawValue) else{return nil}
        ctx.setShadow(offset:CGSize(width:0,height:-1),blur:3,color:CGColor(gray:0,alpha:0.9))
        for (i,line) in lines.enumerated() {
            let bounds=CTLineGetBoundsWithOptions(line,[.useGlyphPathBounds])
            guard bounds.width<CGFloat(width),bounds.height<=66 else{return nil}
            ctx.textPosition=CGPoint(x:CGFloat(width)/2-bounds.midX,y:CGFloat(height)/2+CGFloat(lines.count-1-2*i)*33-bounds.midY)
            CTLineDraw(line,ctx)
        }
        guard let cg=ctx.makeImage(),let image=Photo(cg) else{return nil}
        return (image,rows)
    }
}

// AppleScript omits RSS enclosures even when NetNewsWire displays them.
final class FeedImages: NSObject, XMLParserDelegate {
    static let cache:NSCache<NSURL,FeedImages> = {
        let c=NSCache<NSURL,FeedImages>(); c.countLimit=24; return c
    }()
    let created=Date()
    private(set) var images=[String:URL]()
    private var depth=0, field="", value="", keys=[String]()
    private var best:URL?, rank=0

    func parser(_ parser:XMLParser,didStartElement name:String,namespaceURI:String?,qualifiedName:String?,attributes a:[String:String]) {
        if depth==0 {
            if name=="item" || name=="entry" {depth=1;keys=[];best=nil;rank=0}
            return
        }
        depth+=1
        if depth==2 && ["guid","id","link"].contains(name) {
            field=name;value=""
            if name=="link", (a["rel"] ?? "alternate")=="alternate", let href=a["href"] {keys.append(href)}
        }
        let type=a["type"]?.lowercased() ?? ""
        let score:Int
        switch name {
        case "media:thumbnail": score=1
        case "media:content" where a["medium"]=="image" || type.hasPrefix("image/"): score=2
        case "enclosure" where type.hasPrefix("image/"): score=3
        case "link" where a["rel"]=="enclosure" && type.hasPrefix("image/"): score=3
        default:return
        }
        guard score>rank,let raw=a["url"] ?? a["href"],let url=URL(string:raw),
              url.scheme?.lowercased()=="https",url.host != nil,url.user==nil,url.password==nil else{return}
        best=url;rank=score
    }
    func parser(_ parser:XMLParser,foundCharacters s:String){if !field.isEmpty {value+=s}}
    func parser(_ parser:XMLParser,foundCDATA data:Data){if !field.isEmpty {value+=String(decoding:data,as:UTF8.self)}}
    func parser(_ parser:XMLParser,didEndElement name:String,namespaceURI:String?,qualifiedName:String?) {
        guard depth>0 else{return}
        if depth==2 && name==field {keys.append(value.trimmingCharacters(in:.whitespacesAndNewlines));field=""}
        depth-=1
        if depth==0,let best {for key in keys where !key.isEmpty {images[key]=best}}
    }
    static func lookup(_ story:Story,page:URL,load:(URL)throws->Data=download)->URL? {
        guard var parts=URLComponents(string:story.feed),parts.user==nil,parts.password==nil else{return nil}
        if parts.scheme=="http" && parts.host=="feeds.feedburner.com" {parts.scheme="https"}
        guard parts.scheme=="https",let url=parts.url else{return nil}
        let key=url as NSURL
        let index:FeedImages
        if let old=cache.object(forKey:key),Date().timeIntervalSince(old.created)<900 {index=old}
        else {
            index=FeedImages()
            guard let data=try? load(url) else{return nil}
            do {
                let parser=XMLParser(data:data)
                parser.shouldResolveExternalEntities=false
                parser.delegate=index
                if !parser.parse(){index.images.removeAll()}
            }
            cache.setObject(index,forKey:key)
        }
        return index.images[story.id] ?? index.images[page.absoluteString]
    }
}
