package query

import "regexp"

type Query struct {
	matcher   matcher
	err       error
	signature string
}

type Field struct {
	path Path
	err  error
}

type matcher interface {
	match(map[string]any) bool
}

type matcherFunc func(map[string]any) bool

func (fn matcherFunc) match(doc map[string]any) bool {
	return fn(doc)
}

func Where(path string) Field {
	compiled, err := CompilePath(path)
	if err != nil {
		return Field{err: err}
	}
	return Field{path: compiled}
}

func And(queries ...Query) Query {
	for _, q := range queries {
		if q.err != nil {
			return Query{err: q.err}
		}
	}
	if len(queries) == 0 {
		return Query{signature: "all()"}
	}

	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			for _, q := range queries {
				if !q.Match(doc) {
					return false
				}
			}
			return true
		}),
		signature: joinSignatures("and", queries),
	}
}

func Or(queries ...Query) Query {
	for _, q := range queries {
		if q.err != nil {
			return Query{err: q.err}
		}
	}
	if len(queries) == 0 {
		return Query{
			matcher:   matcherFunc(func(map[string]any) bool { return false }),
			signature: "or()",
		}
	}

	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			for _, q := range queries {
				if q.Match(doc) {
					return true
				}
			}
			return false
		}),
		signature: joinSignatures("or", queries),
	}
}

func Not(q Query) Query {
	if q.err != nil {
		return Query{err: q.err}
	}
	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			return !q.Match(doc)
		}),
		signature: "not(" + q.String() + ")",
	}
}

func (q Query) Match(doc map[string]any) bool {
	if q.err != nil {
		return false
	}
	if q.matcher == nil {
		return true
	}
	return q.matcher.match(doc)
}

func (q Query) Err() error {
	return q.err
}

func (q Query) String() string {
	if q.err != nil {
		return "invalid(" + q.err.Error() + ")"
	}
	if q.signature != "" {
		return q.signature
	}
	return "all()"
}

func (f Field) Eq(value any) Query {
	return f.makeQuery("eq", value, func(current any, ok bool) bool {
		if !ok {
			return false
		}
		return IsEqual(current, value)
	})
}

func (f Field) Ne(value any) Query {
	return f.makeQuery("ne", value, func(current any, ok bool) bool {
		if !ok {
			return false
		}
		return !IsEqual(current, value)
	})
}

func (f Field) Gt(value any) Query {
	return f.compare("gt", value, func(order int) bool { return order > 0 })
}

func (f Field) Gte(value any) Query {
	return f.compare("gte", value, func(order int) bool { return order >= 0 })
}

func (f Field) Lt(value any) Query {
	return f.compare("lt", value, func(order int) bool { return order < 0 })
}

func (f Field) Lte(value any) Query {
	return f.compare("lte", value, func(order int) bool { return order <= 0 })
}

func (f Field) Exists() Query {
	return f.makeQuery("exists", nil, func(_ any, ok bool) bool {
		return ok
	})
}

func (f Field) Contains(value any) Query {
	return f.makeQuery("contains", value, func(current any, ok bool) bool {
		if !ok {
			return false
		}

		if text, ok := current.(string); ok {
			needle, ok := value.(string)
			return ok && containsString(text, needle)
		}

		items, ok := ToSlice(current)
		if !ok {
			return false
		}
		for _, item := range items {
			if IsEqual(item, value) {
				return true
			}
		}
		return false
	})
}

func (f Field) Matches(pattern string) Query {
	if f.err != nil {
		return Query{err: f.err}
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return Query{err: err}
	}

	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			current, ok := f.path.Lookup(doc)
			if !ok {
				return false
			}
			text, ok := current.(string)
			return ok && re.MatchString(text)
		}),
		signature: fieldSignature(f.path.String(), "matches", describeValue(pattern)),
	}
}

func (f Field) Any(q Query) Query {
	if f.err != nil {
		return Query{err: f.err}
	}
	if q.err != nil {
		return Query{err: q.err}
	}

	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			current, ok := f.path.Lookup(doc)
			if !ok {
				return false
			}

			items, ok := ToSlice(current)
			if !ok {
				return false
			}

			for _, item := range items {
				child, ok := ToStringMap(item)
				if !ok {
					continue
				}
				if q.Match(child) {
					return true
				}
			}
			return false
		}),
		signature: fieldSignature(f.path.String(), "any", q.String()),
	}
}

func (f Field) compare(op string, value any, want func(int) bool) Query {
	return f.makeQuery(op, value, func(current any, ok bool) bool {
		if !ok {
			return false
		}
		order, comparable := CompareOrdered(current, value)
		return comparable && want(order)
	})
}

func (f Field) makeQuery(op string, operand any, eval func(any, bool) bool) Query {
	if f.err != nil {
		return Query{err: f.err}
	}

	return Query{
		matcher: matcherFunc(func(doc map[string]any) bool {
			current, ok := f.path.Lookup(doc)
			return eval(current, ok)
		}),
		signature: fieldSignature(f.path.String(), op, describeValue(operand)),
	}
}
