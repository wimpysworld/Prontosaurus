package xcf

import "bytes"

// readScript returns the text of adjacent CDATA sections, which is how the
// vendor editors store "]]>". It takes the bytes of the file, because an XML
// parser changes CRLF. It returns false for content of another form.
func readScript(content []byte) (string, bool) {
	content = bytes.Trim(content, " \t\r\n")
	var text []byte
	for len(content) > 0 {
		section, ok := bytes.CutPrefix(content, []byte("<![CDATA["))
		if !ok {
			return "", false
		}
		part, rest, ok := bytes.Cut(section, []byte("]]>"))
		if !ok {
			return "", false
		}
		text, content = append(text, part...), rest
	}
	return string(text), true
}
