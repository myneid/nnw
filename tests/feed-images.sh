#!/bin/bash
set -eu
cd "$(dirname "$0")/.."
t=$(mktemp -d)
sed -n '1,8p; /^struct Failure:/p' main.swift > "$t/main.swift"
cat >> "$t/main.swift" <<'SWIFT'
func check(_ feed:String,_ id:String,_ page:String,_ xml:Data,_ expected:String?) {
    let story=Story(feed:feed,source:"",id:id,title:"",seen:false,star:false,age:0)
    var loads=0
    for _ in 1...2 {
        let result=FeedImages.lookup(story,page:URL(string:page)!) { url in
            precondition(url.scheme=="https");loads+=1;return xml
        }
        precondition(result?.absoluteString==expected,"Unexpected image: \(String(describing:result))")
    }
    precondition(loads<=1)
}
let xml=Data("""
<rss xmlns:media="http://search.yahoo.com/mrss/"><channel>
<item><guid>one</guid><enclosure type="image/jpeg" url="https://example.org/one"/></item>
<item><link>https://example.org/b</link><media:content medium="image" url="https://example.org/two"/><enclosure type="audio/mp3" url="https://example.org/music"/></item>
</channel></rss>
""".utf8)
check("https://example.org/rss","one","https://example.org/a",xml,"https://example.org/one")
check("https://example.org/rss","two","https://example.org/b",xml,"https://example.org/two")
check("https://example.org/rss","three","https://example.org/c",xml,nil)
if CommandLine.arguments.count==4 {
    let a=CommandLine.arguments
    let data=try Data(contentsOf:URL(fileURLWithPath:a[1]))
    check("http://feeds.feedburner.com/fastcompany/headlines",a[2],a[2],data,a[3])
    let story=Story(feed:"http://feeds.feedburner.com/fastcompany/headlines",source:"",id:a[2],title:"",seen:false,star:false,age:0)
    let photo=try fetchImage(URL(string:a[2])!,lookup:true,story:story)
    print("Decoded",photo.pixels.width,photo.pixels.height)
}
print("Feed images OK")
SWIFT
swiftc -import-objc-header ui.h -Xcc "-I$(xcrun --show-sdk-path)/usr/include/libxml2" "$t/main.swift" Graphics.swift -lncurses -lxml2 -o "$t/check"
"$t/check" "$@"
