package app

import (
	"errors"
	"net/url"
	"strconv"
)

func pageParams(params url.Values) (limit, offset int, err error) {
	limit = 50
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > 100 {
			return 0, 0, errors.New("limit must be 1–100")
		}
	}
	if params.Has("offset") {
		offset, err = strconv.Atoi(params.Get("offset"))
		if err != nil || offset < 0 || offset > 1000000 {
			return 0, 0, errors.New("invalid offset")
		}
	}
	return limit, offset, nil
}
