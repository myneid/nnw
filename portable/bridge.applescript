use framework "Foundation"
use scripting additions
on run argv
    set op to item 1 of argv
    if application "NetNewsWire" is not running then error "Open NetNewsWire first."
    set rows to {}
    set groups to {}
    with timeout of 15 seconds
    tell application "NetNewsWire"
        set accts to (every account whose accountType is cloudkit and active is true)
        if (count of accts) is not 1 then error "Expected one active iCloud account."
        set a to item 1 of accts
        if op is "list" then
            repeat with g in (every folder of a)
                set end of groups to {name of g, id of every feed of g}
            end repeat
        end if
        set nowDate to current date
        repeat with f in (allFeeds of a)
            set fid to id of f
            if op is "list" then
                set stories to {}
                repeat 3 times
                    set {ks, ts, rs, ss, ds, checkKeys} to {id, title, read, starred, arrived date, id} of every article of f
                    if ks is checkKeys then exit repeat
                end repeat
                if ks is not checkKeys then
                    repeat with art in (every article of f)
                        set ttl to title of art
                        if ttl is missing value then set ttl to "(Untitled)"
                        set end of stories to {id of art, ttl, read of art, starred of art, nowDate - (arrived date of art)}
                    end repeat
                else
                repeat with i from 1 to count of ks
                    set ttl to item i of ts
                    if ttl is missing value then set ttl to "(Untitled)"
                    set end of stories to {item i of ks, ttl, item i of rs, item i of ss, nowDate - (item i of ds)}
                end repeat
                end if
                set end of rows to {fid, name of f, stories}
            else
                considering case, diacriticals, punctuation and white space
                    if fid is (item 2 of argv) then
                        set targetID to item 3 of argv
                        set matches to (every article of f whose id is targetID)
                        if (count of matches) is not 1 then error "No unique article match."
                        set art to item 1 of matches
                        if (id of art as text) is not targetID then error "Article ID mismatch."
                        set ttl to title of art
                        if ttl is missing value then set ttl to "(Untitled)"
                        if ttl is not (item 4 of argv) then
                            if op is not "read" or (count of argv) is not 5 then error "Headline changed. Refresh first."
                            set currentLink to url of art
                            if currentLink is missing value then error "Missing article URL."
                            set cachedLink to current application's NSString's stringWithString:(item 5 of argv)
                            if not (cachedLink's isEqualToString:(currentLink as text)) as boolean then error "Headline and URL changed."
                        end if
                        if op is "show" or op is "preview" then
                            set b to html of art
                            if b is missing value or b is "" then set b to contents of art
                            if b is missing value or b is "" then set b to summary of art
                            if b is missing value or b is "" then set b to "(No article text in feed.)"
                            set linkText to url of art
                            if linkText is missing value then set linkText to ""
                            if op is "preview" then
                                set pic to ""
                                try
                                    set pic to image url of art
                                end try
                                if pic is missing value then set pic to ""
                                return linkText & linefeed & pic & linefeed & b
                            end if
                            return linkText & linefeed & b
                        end if
                        if op is "read" then set read of art to true
                        if op is "unread" then set read of art to false
                        if op is "star" then set starred of art to true
                        if op is "unstar" then set starred of art to false
                        repeat 10 times
                            set r to read of art
                            set s to starred of art
                            if (op is "read" and r) or (op is "unread" and not r) or (op is "star" and s) or (op is "unstar" and not s) then return (r as text) & ":" & (s as text)
                            delay 0.1
                        end repeat
                        error "Change not confirmed; refresh."
                    end if
                end considering
            end if
        end repeat
    end tell
    end timeout
    if op is not "list" then error "Feed not found."
    set payload to current application's NSJSONSerialization's dataWithJSONObject:{groups, rows} options:0 |error|:(missing value)
    return (current application's NSString's alloc()'s initWithData:payload encoding:4) as text
end run
