on run argv
	set inPath to item 1 of argv
	set outPath to item 2 of argv
	set TB to (ASCII character 9)
	set LF to (ASCII character 10)
	set outText to ""
	tell application "Microsoft Excel"
		set wb to open workbook workbook file name inPath
		delay 2
		set ws to sheet 1 of wb
		set column width of range "A:A" of ws to 80
		calculate full
		delay 2
		repeat with r from 1 to 3641 by 8
			set t to string value of cell r of column 1 of ws
			set outText to outText & r & TB & t & LF
		end repeat
		close wb saving no
	end tell
	set fh to open for access POSIX file outPath with write permission
	set eof fh to 0
	write outText to fh as «class utf8»
	close access fh
end run
