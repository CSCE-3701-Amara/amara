package domain

import (
	"regexp"
	"strconv"
	"strings"
)

type complexityLoop struct {
	start, bodyStart, bodyEnd int
	header, body              string
}

var (
	curlyLoopPattern           = regexp.MustCompile(`\b(for|while)\b`)
	pythonLoopPattern          = regexp.MustCompile(`(?m)^([ \t]*)(for|while)\b[^\n:]*:`)
	pythonFunctionPattern      = regexp.MustCompile(`(?m)^\s*def\s+([A-Za-z_]\w*)\s*\(`)
	goFunctionPattern          = regexp.MustCompile(`\bfunc\s+([A-Za-z_]\w*)\s*\(`)
	jsFunctionPattern          = regexp.MustCompile(`\bfunction\s+([A-Za-z_]\w*)\s*\(`)
	cppFunctionPattern         = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\([^;{}]*\)\s*\{`)
	controlFlowNames           = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true}
	geometricUpdatePattern     = regexp.MustCompile(`(?:\*=|/=|//=|<<=|>>=)\s*2\b`)
	geometricAssignmentPattern = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*=\s*([A-Za-z_]\w*)\s*(?:\*|/|//|<<|>>)\s*2\b`)
)

// EstimateTimeComplexity returns a conservative source-shape estimate. It is
// not a runtime benchmark or a proof of the algorithm's asymptotic complexity.
func EstimateTimeComplexity(language, source string) string {
	const maxSourceBytes = 64 * 1024
	const maxLoops = 64
	if len(source) > maxSourceBytes {
		return "Unknown"
	}
	code := maskCommentsAndStrings(language, source)
	loopPattern := curlyLoopPattern
	if strings.EqualFold(language, "python") {
		loopPattern = pythonLoopPattern
	}
	if len(loopPattern.FindAllStringIndex(code, maxLoops+1)) > maxLoops || hasRecursiveCall(code) {
		return "Unknown"
	}
	loops := findComplexityLoops(language, code)
	if len(loops) == 0 {
		return "O(1)"
	}

	maxLinear, maxLogarithmic := 0, 0
	for _, loop := range loops {
		linear, logarithmic := 1, 0
		if isLogarithmicLoop(loop) {
			linear, logarithmic = 0, 1
		}
		for _, parent := range loops {
			if parent.start <= loop.start && loop.start < parent.bodyEnd &&
				(parent.start != loop.start) {
				if isLogarithmicLoop(parent) {
					logarithmic++
				} else {
					linear++
				}
			}
		}
		if linear > maxLinear || (linear == maxLinear && logarithmic > maxLogarithmic) {
			maxLinear, maxLogarithmic = linear, logarithmic
		}
	}

	switch {
	case maxLinear == 0 && maxLogarithmic == 1:
		return "O(log n)"
	case maxLinear == 1 && maxLogarithmic == 1:
		return "O(n log n)"
	case maxLinear == 1:
		return "O(n)"
	case maxLinear > 1 && maxLogarithmic == 0:
		return "O(n^" + itoa(maxLinear) + ")"
	case maxLinear > 1:
		return "O(n^" + itoa(maxLinear) + " log n)"
	case maxLogarithmic > 1:
		return "O((log n)^" + itoa(maxLogarithmic) + ")"
	default:
		return "O(1)"
	}

}

func isLogarithmicLoop(loop complexityLoop) bool {
	if geometricUpdatePattern.MatchString(loop.header) || hasGeometricAssignment(loop.header, "") {
		return true
	}
	variable := ""
	if match := regexp.MustCompile(`^\s*(?:let|var|const)?\s*([A-Za-z_]\w*)\s*=`).FindStringSubmatch(loop.header); len(match) > 1 {
		variable = match[1]
	} else if match := regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*(?:<|>|<=|>=|!=)`).FindStringSubmatch(loop.header); len(match) > 1 {
		variable = match[1]
	}
	if variable == "" {
		return false
	}
	pattern := regexp.MustCompile(`\b` + regexp.QuoteMeta(variable) + `\s*(?:\*=|/=|//=|<<=|>>=)\s*2\b`)
	return pattern.MatchString(loop.body) || hasGeometricAssignment(loop.body, variable)
}

func hasGeometricAssignment(value, variable string) bool {
	for _, match := range geometricAssignmentPattern.FindAllStringSubmatch(value, -1) {
		if match[1] == match[2] && (variable == "" || match[1] == variable) {
			return true
		}
	}
	return false
}

func findComplexityLoops(language, code string) []complexityLoop {
	var loops []complexityLoop
	if !strings.EqualFold(language, "python") {
		for _, match := range curlyLoopPattern.FindAllStringIndex(code, -1) {
			keywordEnd := match[1]
			for keywordEnd < len(code) && (code[keywordEnd] == ' ' || code[keywordEnd] == '\t') {
				keywordEnd++
			}
			headerStart, headerEnd, bodyStart := keywordEnd, -1, -1
			if keywordEnd < len(code) && code[keywordEnd] == '(' {
				headerEnd = matchingDelimiter(code, keywordEnd, '(', ')')
				if headerEnd < 0 {
					continue
				}
				headerStart++
				bodyStart = headerEnd + 1
				for bodyStart < len(code) && (code[bodyStart] == ' ' || code[bodyStart] == '\t' || code[bodyStart] == '\r') {
					bodyStart++
				}
			} else if strings.TrimSpace(code[match[0]:match[1]]) == "for" {
				bodyStart = strings.IndexByte(code[keywordEnd:], '{')
				if bodyStart < 0 {
					continue
				}
				bodyStart += keywordEnd
				headerEnd = bodyStart
			} else {
				continue
			}
			bodyEnd := bodyStart
			if bodyStart < len(code) && code[bodyStart] == '{' {
				if end := matchingDelimiter(code, bodyStart, '{', '}'); end >= 0 {
					bodyEnd = end + 1
				}
			} else {
				bodyEnd = statementEnd(code, bodyStart)
			}
			loops = append(loops, complexityLoop{
				start: match[0], bodyStart: bodyStart, bodyEnd: bodyEnd,
				header: code[headerStart:headerEnd], body: code[bodyStart:bodyEnd],
			})
		}
	}

	if strings.EqualFold(language, "python") {
		for _, match := range pythonLoopPattern.FindAllStringSubmatchIndex(code, -1) {
			start, colon := match[0], match[1]-1
			indent := len(code[match[2]:match[3]])
			lineEnd := strings.IndexByte(code[colon:], '\n')
			if lineEnd < 0 {
				lineEnd = len(code) - colon
			}
			lineEnd += colon
			bodyStart := colon + 1
			bodyEnd := lineEnd
			if strings.TrimSpace(code[bodyStart:lineEnd]) == "" {
				bodyStart = lineEnd
				if bodyStart < len(code) {
					bodyStart++
				}
				bodyEnd = len(code)
				for pos := bodyStart; pos < len(code); {
					next := strings.IndexByte(code[pos:], '\n')
					end := len(code)
					if next >= 0 {
						end = pos + next
					}
					line := code[pos:end]
					if strings.TrimSpace(line) != "" && len(line)-len(strings.TrimLeft(line, " \t")) <= indent {
						bodyEnd = pos
						break
					}
					if end == len(code) {
						break
					}
					pos = end + 1
				}
			}
			loops = append(loops, complexityLoop{
				start: start, bodyStart: bodyStart, bodyEnd: bodyEnd,
				header: code[match[5]:colon], body: code[bodyStart:bodyEnd],
			})
		}
	}
	return loops
}

func maskCommentsAndStrings(language, source string) string {
	code := []byte(source)
	python := strings.EqualFold(language, "python")
	for i := 0; i < len(code); {
		switch {
		case !python && i+1 < len(code) && code[i] == '/' && code[i+1] == '/':
			i = maskToLineEnd(code, i)
		case i+1 < len(code) && code[i] == '/' && code[i+1] == '*':
			code[i], code[i+1] = ' ', ' '
			i += 2
			for i+1 < len(code) && !(code[i] == '*' && code[i+1] == '/') {
				if code[i] != '\n' {
					code[i] = ' '
				}
				i++
			}
			if i+1 < len(code) {
				code[i], code[i+1] = ' ', ' '
				i += 2
			}
		case python && code[i] == '#':
			i = maskToLineEnd(code, i)
		case code[i] == '\'' || code[i] == '"' || code[i] == '`':
			quote := code[i]
			quoteWidth := 1
			if python && quote != '`' && i+2 < len(code) &&
				code[i+1] == quote && code[i+2] == quote {
				quoteWidth = 3
			}
			for j := 0; j < quoteWidth; j++ {
				code[i+j] = ' '
			}
			i += quoteWidth
			for i < len(code) {
				if quoteWidth == 3 && i+2 < len(code) &&
					code[i] == quote && code[i+1] == quote && code[i+2] == quote {
					code[i], code[i+1], code[i+2] = ' ', ' ', ' '
					i += 3
					break
				}
				if code[i] == '\\' && i+1 < len(code) {
					code[i] = ' '
					if code[i+1] != '\n' {
						code[i+1] = ' '
					}
					i += 2
					continue
				}
				if quoteWidth == 1 && code[i] == quote {
					code[i] = ' '
					i++
					break
				}
				if code[i] != '\n' {
					code[i] = ' '
				}
				i++
			}
		default:
			i++
		}
	}
	return string(code)
}

func maskToLineEnd(code []byte, start int) int {
	for start < len(code) && code[start] != '\n' {
		code[start] = ' '
		start++
	}
	return start
}

func matchingDelimiter(code string, start int, open, close byte) int {
	depth := 0
	for i := start; i < len(code); i++ {
		switch code[i] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func statementEnd(code string, start int) int {
	for i := start; i < len(code); i++ {
		if code[i] == ';' || code[i] == '\n' {
			return i
		}
		if code[i] == '{' {
			if end := matchingDelimiter(code, i, '{', '}'); end >= 0 {
				return end + 1
			}
		}
	}
	return len(code)
}

func hasRecursiveCall(code string) bool {
	for _, match := range pythonFunctionPattern.FindAllStringSubmatchIndex(code, -1) {
		name := code[match[4]:match[5]]
		lineEnd := strings.IndexByte(code[match[0]:], '\n')
		bodyStart := len(code)
		if lineEnd >= 0 {
			bodyStart = match[0] + lineEnd + 1
		}
		indent := len(code[match[2]:match[3]])
		bodyEnd := bodyStart
		for bodyEnd < len(code) {
			lineEnd := strings.IndexByte(code[bodyEnd:], '\n')
			end := len(code)
			if lineEnd >= 0 {
				end = bodyEnd + lineEnd
			}
			line := code[bodyEnd:end]
			if strings.TrimSpace(line) != "" && len(line)-len(strings.TrimLeft(line, " \t")) <= indent {
				break
			}
			if end == len(code) {
				bodyEnd = end
				break
			}
			bodyEnd = end + 1
		}
		if bodyStart < bodyEnd && hasNamedCall(code[bodyStart:bodyEnd], name) {
			return true
		}
	}
	for _, pattern := range []*regexp.Regexp{goFunctionPattern, jsFunctionPattern, cppFunctionPattern} {
		for _, match := range pattern.FindAllStringSubmatchIndex(code, -1) {
			name := code[match[2]:match[3]]
			if controlFlowNames[name] {
				continue
			}
			open := strings.IndexByte(code[match[0]:match[1]], '(') + match[0]
			close := matchingDelimiter(code, open, '(', ')')
			if close < 0 {
				continue
			}
			bodyStart := strings.IndexByte(code[close:], '{')
			if bodyStart < 0 {
				continue
			}
			bodyStart += close
			bodyEnd := matchingDelimiter(code, bodyStart, '{', '}')
			if bodyEnd >= 0 && hasNamedCall(code[bodyStart+1:bodyEnd], name) {
				return true
			}
		}
	}
	return false
}

func hasNamedCall(source, name string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\(`).MatchString(source)
}

func itoa(value int) string {
	return strconv.Itoa(value)
}
