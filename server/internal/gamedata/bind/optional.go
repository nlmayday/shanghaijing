package bind

// optParams reads parameters of one set that the data line has been asked to
// add: present values bind, absent ones bind to zero and are recorded as gaps.
type optParams struct {
	res Resolver
	set string
	c   *bctx
	err error
}

func (o *optParams) lookup(key string) (any, bool) {
	ps, ok := o.res.Src.ParamSet(o.set)
	if !ok {
		return nil, false
	}
	p, ok := ps.Params[key]
	return p.Value, ok
}

func (o *optParams) fail(err error) {
	if o.err == nil {
		o.err = err
	}
}

func (o *optParams) int(key, why string) int64 {
	v, ok := o.lookup(key)
	if !ok {
		o.c.gap("param:%s/%s 未录入（%s），按 0 绑定", o.set, key, why)
		return 0
	}
	n, _ := v.(int64)
	return n
}

// metres reads key, or the fallback key of the same set when key is absent
// (recorded as a gap).
func (o *optParams) metres(key, fallback, why string) int64 {
	v, ok := o.lookup(key)
	if !ok {
		o.c.gap("param:%s/%s 未录入（%s），暂取 %s", o.set, key, why, fallback)
		if v, ok = o.lookup(fallback); !ok {
			return 0
		}
	}
	mm, err := metresToMillimetres(v)
	if err != nil {
		o.fail(err)
	}
	return mm
}

// metresOrZero is metres for a key that has no fallback: absent is 0 and a gap.
func (o *optParams) metresOrZero(key, why string) int64 {
	v, ok := o.lookup(key)
	if !ok {
		o.c.gap("param:%s/%s 未录入（%s）", o.set, key, why)
		return 0
	}
	mm, err := metresToMillimetres(v)
	if err != nil {
		o.fail(err)
	}
	return mm
}

func (o *optParams) strings(key, why string) []string {
	v, ok := o.lookup(key)
	if !ok {
		o.c.gap("param:%s/%s 未录入（%s），按空列表绑定", o.set, key, why)
		return nil
	}
	if s, ok := v.(string); ok {
		return []string{s}
	}
	var out []string
	for _, e := range asList(v) {
		out = append(out, asString(e))
	}
	return out
}
