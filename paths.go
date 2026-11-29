package sitepaths

import (
	"strings"
	"unicode/utf8"
)

// deepest is the most segments a path is read to. No site has a page
// deeper, and reading on would cost time that whoever writes a long
// address decides.
const deepest = 64

// A reading is a path as it was read.
type reading struct {
	// The path's plain form.
	plain string
	// Every place the path stands at on the way there, each the plain
	// form of a start of it, and its plain form last. A server that does
	// not resolve dots finds a route by the path as it is written, so
	// /admin/../users stands in /admin to that server though its plain
	// form is /users.
	stood []string
	// Whether the path has more segments than are read.
	deep bool
}

// Plain is a path as the most forgiving server would read it: escapes
// decoded, a backslash or a doubled slash as one slash, what follows a
// semicolon in a segment left out, dots resolved, the letters A to Z
// made small. Some servers take what follows a semicolon for parameters
// of the segment and find the route without them.
//
// The reading is held to two lists that every implementation of it
// shares, in testdata/vectors.
func Plain(path string) string {
	return read(path, true).plain
}

// read reads a path as it was asked for, escapes and all. A wall asks
// only where a path stands and whether it is deeper than paths are
// read: with `whole` false its segments are read no further than says
// that. Where a path stands is written anew at each segment, so a path
// of many segments read whole costs their number times its length.
func read(path string, whole bool) reading {
	merged := path
	if !readsAsWritten(path) {
		merged = respelled(path)
	}
	endsInSlash := strings.HasSuffix(merged, "/")
	slash := endsInSlash
	// Where the path stands so far.
	place := ""
	stood := make([]string, 0, min(strings.Count(merged, "/"), deepest)+1)
	segments := 0
	for rest := merged; rest != ""; {
		var segment string
		segment, rest, _ = strings.Cut(rest, "/")
		piece, _, _ := strings.Cut(segment, ";")
		if piece == "" {
			continue
		}
		segments++
		if !whole && segments > deepest {
			break
		}
		if piece == "." || piece == ".." {
			if piece == ".." {
				place = place[:max(strings.LastIndexByte(place, '/'), 0)]
			}
			slash = true
			continue
		}
		place += "/" + piece
		if segments <= deepest {
			stood = append(stood, place)
		}
		slash = endsInSlash
	}
	plain := place
	switch {
	case place == "":
		plain = "/"
	case slash:
		plain += "/"
	}
	if len(stood) == 0 || stood[len(stood)-1] != plain {
		stood = append(stood, plain)
	}
	return reading{plain: plain, stood: stood, deep: segments > deepest}
}

// readsAsWritten says whether a path has no escape, no backslash, none
// of the letters A to Z and no byte beyond ASCII. Most paths have none,
// and are read as they are, with no copy made of them.
func readsAsWritten(path string) bool {
	for at := 0; at < len(path); at++ {
		letter := path[at]
		if letter == '%' || letter == '\\' || letter >= utf8.RuneSelf || letter >= 'A' && letter <= 'Z' {
			return false
		}
	}
	return true
}

// respelled is a path with its escapes read, each as the byte it names,
// its bytes read as letters, a backslash as a slash, and the letters A
// to Z made small.
func respelled(path string) string {
	bytes := make([]byte, 0, len(path))
	for at := 0; at < len(path); {
		if path[at] == '%' && at+2 < len(path) && isHex(path[at+1]) && isHex(path[at+2]) {
			bytes = append(bytes, unhex(path[at+1])<<4|unhex(path[at+2]))
			at += 3
		} else {
			bytes = append(bytes, path[at])
			at++
		}
	}
	bytes = lettered(bytes)
	for at, letter := range bytes {
		switch {
		case letter == '\\':
			bytes[at] = '/'
		case letter >= 'A' && letter <= 'Z':
			bytes[at] = letter + ('a' - 'A')
		}
	}
	return string(bytes)
}

func isHex(letter byte) bool {
	return letter >= '0' && letter <= '9' || letter >= 'a' && letter <= 'f' || letter >= 'A' && letter <= 'F'
}

func unhex(letter byte) byte {
	switch {
	case letter >= 'a':
		return letter - 'a' + 10
	case letter >= 'A':
		return letter - 'A' + 10
	}
	return letter - '0'
}

// lettered reads bytes as letters. Bytes that are no letter read as the
// mark for one: one mark for each run of bytes that begins a letter and
// does not end it, and one for each byte that begins none. That is how
// every other implementation of the reading takes them, and not how
// this language does by itself, which gives a mark for every byte.
func lettered(bytes []byte) []byte {
	if utf8.Valid(bytes) {
		return bytes
	}
	letters := make([]byte, 0, len(bytes))
	for at := 0; at < len(bytes); {
		letter, size := utf8.DecodeRune(bytes[at:])
		if letter != utf8.RuneError || size > 1 {
			letters = append(letters, bytes[at:at+size]...)
			at += size
			continue
		}
		letters = utf8.AppendRune(letters, utf8.RuneError)
		at += begun(bytes[at:])
	}
	return letters
}

// begun is how many bytes at the start of what is no letter still begin
// one: at least the first.
func begun(bytes []byte) int {
	first := bytes[0]
	var more int
	low, high := byte(0x80), byte(0xBF)
	switch {
	case first >= 0xC2 && first <= 0xDF:
		more = 1
	case first == 0xE0:
		more, low = 2, 0xA0
	case first >= 0xE1 && first <= 0xEC, first == 0xEE, first == 0xEF:
		more = 2
	case first == 0xED:
		more, high = 2, 0x9F
	case first == 0xF0:
		more, low = 3, 0x90
	case first >= 0xF1 && first <= 0xF3:
		more = 3
	case first == 0xF4:
		more, high = 3, 0x8F
	default:
		return 1
	}
	taken := 1
	for taken <= more && taken < len(bytes) {
		next := bytes[taken]
		if next < low || next > high {
			break
		}
		taken++
		low, high = 0x80, 0xBF
	}
	return taken
}
