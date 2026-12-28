package mcf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

const (
	headerSize = 100
	// maxRows is the limit for all the tables together.
	maxRows = 50_000
	// maxSQL limits the CREATE TABLE text. The longest of the vendor has less than 1 kB.
	maxSQL = 1 << 16
)

// database reads whole tables of a SQLite 3 file. It has no way to write.
type database struct {
	data   []byte
	size   int // The size of a page.
	usable int // The part of a page that SQLite uses.
	tables map[string]table
	rowsIn int // The rows that all the walks have read.
}

type table struct {
	root uint32
	sql  string
}

func damaged(format string, args ...any) error {
	return fmt.Errorf("mcf: "+format, args...)
}

// open checks the header and reads the list of tables.
func open(data []byte) (*database, error) {
	if !bytes.HasPrefix(data, []byte("SQLite format 3\x00")) {
		return nil, fmt.Errorf("%w: mcf: the file is not a SQLite 3 database", ccf.ErrOtherFile)
	}
	if len(data) < headerSize {
		return nil, damaged("the file ends in its header")
	}
	size := int(binary.BigEndian.Uint16(data[16:]))
	if size == 1 {
		size = 1 << 16
	}
	db := &database{data: data, size: size, usable: size - int(data[20]), tables: map[string]table{}}
	switch {
	case size < 512 || size&(size-1) != 0:
		return nil, damaged("the page size is %d", size)
	case db.usable < 480: // The limit of SQLite.
		return nil, damaged("a page has %d reserved bytes", data[20])
	case len(data)%size != 0:
		return nil, damaged("the file does not end at the end of a page")
	case data[18] != 1 || data[19] != 1:
		return nil, fmt.Errorf("%w: mcf: the database uses a write-ahead log", ccf.ErrUnsupported)
	}
	if format := binary.BigEndian.Uint32(data[44:]); format > 4 { // It is 0 without a table.
		return nil, fmt.Errorf("%w: mcf: the schema format is %d", ccf.ErrUnsupported, format)
	}
	if encoding := binary.BigEndian.Uint32(data[56:]); encoding > 1 { // The same.
		return nil, fmt.Errorf("%w: mcf: the text encoding is %d, not UTF-8", ccf.ErrUnsupported, encoding)
	}
	// The columns are type, name, tbl_name, rootpage and sql.
	err := db.walk(1, func(_ int64, payload []byte) error {
		row, err := record(payload, []int{0, 1, -1, 2, 3}, 4)
		if err != nil {
			return err
		}
		name := strings.ToLower(text(row[1]))
		if _, found := db.tables[name]; found || text(row[0]) != "table" {
			return nil
		}
		root, _ := row[2].(int64)
		if root < 1 || root > math.MaxUint32 {
			root = 0 // A walk refuses it. A virtual table has no root page.
		}
		db.tables[name] = table{uint32(root), text(row[3])} // #nosec G115 -- The lines above limit it.
		return nil
	})
	return db, err
}

func (db *database) has(name string) bool {
	_, ok := db.tables[strings.ToLower(name)]
	return ok
}

// rows returns the named columns of each row, in the order of the row ids. An
// absent table has no rows, and an absent column has the value nil.
func (db *database) rows(name string, columns ...string) ([][]any, error) {
	t, ok := db.tables[strings.ToLower(name)]
	if !ok {
		return nil, nil
	}
	names, key, ok := tableColumns(t.sql)
	if !ok {
		return nil, fmt.Errorf("%w: mcf: the definition of the table %s has a form that Prontosaurus cannot read", ccf.ErrUnsupported, name)
	}
	slots := make([]int, len(names))
	for i, n := range names {
		slots[i] = slices.IndexFunc(columns, func(c string) bool { return strings.EqualFold(c, n) })
	}
	var rows [][]any
	err := db.walk(t.root, func(id int64, payload []byte) error {
		row, err := record(payload, slots, len(columns))
		if err != nil {
			return err
		}
		if key >= 0 && slots[key] >= 0 && row[slots[key]] == nil {
			row[slots[key]] = id
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w (table %s)", err, name)
	}
	return rows, nil
}

// sqlWord matches a quoted name or text, a word, the start of a comment, or one
// other character.
var sqlWord = regexp.MustCompile("'(?:[^']|'')*'|\"(?:[^\"]|\"\")*\"|`(?:[^`]|``)*`|\\[[^]]*]|[\\w$\\x{80}-\\x{10FFFF}]+|--|/\\*|\\S")

func quoted(word string) bool { return strings.IndexByte("'\"`[", word[0]) >= 0 }

func unquote(word string) string {
	quote := word[:1]
	switch {
	case !quoted(word):
		return word
	case quote == "[": // It has no escape for a bracket.
		return word[1 : len(word)-1]
	}
	return strings.ReplaceAll(word[1:len(word)-1], quote+quote, quote)
}

// isAny ignores case. It returns false for a quoted word.
func isAny(names ...string) func(string) bool {
	return func(word string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, word) })
	}
}

// tableColumns takes the column names from a CREATE TABLE text. The key is the
// index of the column that is the row id, or -1. SQLite stores that column as
// NULL. The result ok is false for a text that this function does not
// understand, because a guess can give the values of another column.
func tableColumns(sql string) (names []string, key int, ok bool) {
	if len(sql) > maxSQL {
		return nil, 0, false
	}
	words := sqlWord.FindAllString(sql, -1)
	// A quote without its end is a word of one character.
	if slices.ContainsFunc(words, isAny("--", "/*", "'", `"`, "`", "[")) ||
		len(words) < 4 || !isAny("CREATE")(words[0]) || !isAny("TABLE")(words[1]) || words[3] != "(" {
		return nil, 0, false
	}
	key = -1
	var integers []bool // The type of each column is INTEGER.
	start, depth := 4, 0
	for i := start; i < len(words); i++ {
		switch w := words[i]; {
		case w == "(":
			depth++
			continue
		case w == ")" && depth > 0:
			depth--
			continue
		case depth > 0 || w != "," && w != ")":
			continue
		}
		part := words[start:i]
		start = i + 1
		switch {
		case len(part) == 0:
			return nil, 0, false
		case isAny("CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN")(part[0]):
			column, ok := tableKey(part)
			if !ok {
				return nil, 0, false
			}
			if at := slices.IndexFunc(names, isAny(column)); at >= 0 && integers[at] {
				key = at
			}
		default:
			integer, primary, ok := columnType(part[1:])
			if !ok {
				return nil, 0, false
			}
			if integer && primary {
				key = len(names)
			}
			names, integers = append(names, unquote(part[0])), append(integers, integer)
		}
		if words[i] == ")" {
			return names, key, true
		}
	}
	return nil, 0, false
}

// columnType reads the text after the name of a column. SQLite uses the row id
// for a primary key of exactly the type INTEGER, but not with DESC.
func columnType(words []string) (integer, primary, ok bool) {
	end := slices.IndexFunc(words, isAny("CONSTRAINT", "PRIMARY", "NOT", "NULL", "UNIQUE", "CHECK", "DEFAULT", "COLLATE", "REFERENCES"))
	if end < 0 {
		end = len(words)
	}
	// AS starts the expression of a generated column. A row does not store each one.
	if slices.ContainsFunc(words[:end], quoted) || slices.ContainsFunc(words, isAny("AS", "GENERATED")) {
		return false, false, false
	}
	at := slices.IndexFunc(words, isAny("PRIMARY"))
	primary = at >= 0 && (at+2 >= len(words) || !isAny("DESC")(words[at+2]))
	return end == 1 && isAny("INTEGER")(words[0]), primary, true
}

// tableKey returns the column of a PRIMARY KEY in the constraints of a table. The
// name is empty without such a key and for a key of several columns. SQLite uses
// the row id here also with DESC.
func tableKey(words []string) (column string, ok bool) {
	at := slices.IndexFunc(words, isAny("PRIMARY"))
	if at < 0 {
		return "", true
	}
	words = words[at:]
	if len(words) < 5 { // PRIMARY KEY ( name )
		return "", false
	}
	column, words = unquote(words[3]), words[4:]
	if len(words) > 1 && isAny("ASC", "DESC")(words[0]) {
		words = words[1:]
	}
	switch words[0] {
	case ")":
		return column, true
	case ",":
		return "", true
	}
	return "", false
}

// walk calls each for every row of the table at the root page. It uses a page
// only once, so a cycle ends, and the payloads together are not larger than
// the file.
func (db *database) walk(root uint32, each func(id int64, payload []byte) error) error {
	seen := make([]bool, len(db.data)/db.size)
	page := func(n uint32) ([]byte, error) {
		if n < 1 || int64(n) > int64(len(seen)) {
			return nil, damaged("page %d is not in the file", n)
		}
		if seen[n-1] {
			return nil, damaged("a table uses page %d two times", n)
		}
		seen[n-1] = true
		return db.data[int(n-1)*db.size:][:db.usable], nil
	}
	var visit func(n uint32) error
	visit = func(n uint32) error {
		p, err := page(n)
		if err != nil {
			return err
		}
		start := 0
		if n == 1 {
			start = headerSize
		}
		kind, cells, header := p[start], int(binary.BigEndian.Uint16(p[start+3:])), 8
		switch kind {
		case 5:
			header = 12
		case 13:
		default:
			return damaged("page %d has the type %d, which is not a table page", n, kind)
		}
		pointers := start + header
		content := pointers + 2*cells
		if content > db.usable {
			return damaged("page %d has %d cells, which is too many", n, cells)
		}
		used := 0
		for i := range cells {
			at := int(binary.BigEndian.Uint16(p[pointers+2*i:]))
			if at < content || at+4 > db.usable {
				return damaged("page %d has a cell at offset %d", n, at)
			}
			if kind == 5 {
				if err := visit(binary.BigEndian.Uint32(p[at:])); err != nil {
					return err
				}
				continue
			}
			if db.rowsIn++; db.rowsIn > maxRows {
				return fmt.Errorf("%w: mcf: the project has more than %d rows", ccf.ErrUnsupported, maxRows)
			}
			id, payload, local, err := db.cell(p[at:], page)
			if err != nil {
				return fmt.Errorf("%w (page %d)", err, n)
			}
			// Cells that share their bytes would make a small file very large.
			if used += local; used > db.usable {
				return damaged("the cells of page %d overlap", n)
			}
			if err := each(id, payload); err != nil {
				return fmt.Errorf("%w (page %d)", err, n)
			}
		}
		if kind == 5 {
			return visit(binary.BigEndian.Uint32(p[start+8:]))
		}
		return nil
	}
	return visit(root)
}

// cell reads the row at the start of p. The result local is the number of
// payload bytes in p itself. The overflow pages hold the others.
func (db *database) cell(p []byte, page func(uint32) ([]byte, error)) (id int64, payload []byte, local int, err error) {
	length, n := varint(p)
	key, m := varint(p[n:])
	if n == 0 || m == 0 {
		return 0, nil, 0, damaged("a row ends in its header")
	}
	if length > uint64(len(db.data)) {
		return 0, nil, 0, damaged("a row has the length %d", length)
	}
	p = p[n+m:]
	id, size := int64(key), int(length) // #nosec G115 -- The id has a sign, and the file limits the length.

	// The formula of the SQLite file format for a table leaf.
	local = size
	if most := db.usable - 35; size > most {
		least := (db.usable-12)*32/255 - 23
		if local = least + (size-least)%(db.usable-4); local > most {
			local = least
		}
	}
	if local == size {
		if size > len(p) {
			return 0, nil, 0, damaged("a row ends after its page")
		}
		return id, p[:size], local, nil
	}
	if local+4 > len(p) {
		return 0, nil, 0, damaged("a row ends after its page")
	}
	payload = slices.Clone(p[:local])
	next := binary.BigEndian.Uint32(p[local:])
	for len(payload) < size {
		o, err := page(next)
		if err != nil {
			return 0, nil, 0, err
		}
		next = binary.BigEndian.Uint32(o)
		o = o[4:]
		payload = append(payload, o[:min(len(o), size-len(payload))]...)
	}
	return id, payload, local, nil
}

// varint returns the length 0 when p ends too soon.
func varint(p []byte) (value uint64, length int) {
	for i, b := range p[:min(len(p), 9)] {
		if i == 8 {
			return value<<8 | uint64(b), 9
		}
		value = value<<7 | uint64(b&0x7f)
		if b < 0x80 {
			return value, i + 1
		}
	}
	return 0, 0
}

// record reads the values of a row. Slots has the place in the result for each
// column of the table, or -1. A value is nil, an int64, a float64, a string or
// a []byte.
func record(p []byte, slots []int, width int) ([]any, error) {
	size, n := varint(p)
	if n == 0 || size > uint64(len(p)) || int(size) < n { // #nosec G115 -- The length of p limits it.
		return nil, damaged("a record has a damaged header")
	}
	header, body := p[n:size], p[size:]
	row := make([]any, width)
	for _, slot := range slots {
		if len(header) == 0 {
			break // The row is older than the last columns.
		}
		kind, n := varint(header)
		if n == 0 {
			return nil, damaged("a record has a damaged header")
		}
		header = header[n:]
		var length uint64
		switch {
		case kind <= 4:
			length = kind
		case kind == 5:
			length = 6
		case kind <= 7:
			length = 8
		case kind <= 9:
		case kind <= 11:
			return nil, damaged("a record has a value of the type %d", kind)
		default:
			length = (kind - 12) / 2
		}
		if length > uint64(len(body)) {
			return nil, damaged("a value ends after its record")
		}
		if slot >= 0 {
			row[slot] = value(kind, body[:length])
		}
		body = body[length:]
	}
	return row, nil
}

func value(kind uint64, p []byte) any {
	switch {
	case kind == 0:
		return nil
	case kind == 7:
		return math.Float64frombits(binary.BigEndian.Uint64(p))
	case kind == 8:
		return int64(0)
	case kind == 9:
		return int64(1)
	case kind < 7:
		n := int64(int8(p[0])) // #nosec G115 -- The first byte holds the sign.
		for _, b := range p[1:] {
			n = n<<8 | int64(b)
		}
		return n
	case kind%2 == 0:
		return p
	}
	return decodeText(p)
}

// decodeText reads text that is not UTF-8 as Latin-1. The vendor program
// writes Windows code page bytes, and the file does not record the code page.
func decodeText(p []byte) string {
	if utf8.Valid(p) {
		return string(p)
	}
	var out strings.Builder
	for _, b := range p {
		out.WriteRune(rune(b))
	}
	return out.String()
}

// text returns any value as text. The declared type of a column does not limit
// the values in it.
func text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []byte:
		return decodeText(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return ""
}

// number returns a value as a whole number, also when a text column holds it.
// Any other value gives 0 and false.
func number(v any) (int64, bool) {
	if n, ok := v.(int64); ok {
		return n, true
	}
	n, err := strconv.ParseInt(strings.TrimSpace(text(v)), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
