package dbstruct

import (
	"durl/app/share/tool"
	"errors"
	"github.com/go-sql-driver/mysql"
	"github.com/xormplus/xorm"
)

var ErrCodeConflict = errors.New("short code already exists")

// CreateShortURL serializes allocation on the existing sequence row. The unique
// index is the final authority for both generated and custom codes.
func CreateShortURL(engine *xorm.EngineGroup, code, target string, expiration, frozen int) (*UrlStruct, error) {
	for attempt := 0; attempt < 100; attempt++ {
		s := engine.NewSession()
		if err := s.Begin(); err != nil {
			s.Close()
			return nil, err
		}
		var seq ShortNumStruct
		found, err := s.SQL("SELECT * FROM durl_short_num WHERE id=1 FOR UPDATE").Get(&seq)
		if err != nil || !found {
			s.Rollback()
			s.Close()
			if err == nil {
				err = errors.New("short code sequence is missing")
			}
			return nil, err
		}
		num := seq.MaxNum + 1
		_, err = s.Exec("UPDATE durl_short_num SET max_num=?, version=version+1 WHERE id=1", num)
		key := code
		if key == "" {
			key = tool.Base62Encode(num)
		}
		row := &UrlStruct{ShortNum: num, ShortCode: key, FullUrl: target, ExpirationTime: expiration, IsFrozen: frozen}
		if err == nil {
			_, err = s.Insert(row)
		}
		if err != nil {
			var duplicate *mysql.MySQLError
			if errors.As(err, &duplicate) && duplicate.Number == 1062 {
				// Advance the allocator even when a custom code already occupies this value.
				commitErr := s.Commit()
				s.Close()
				if commitErr != nil {
					return nil, commitErr
				}
				if code != "" {
					return nil, ErrCodeConflict
				}
				continue
			}
			s.Rollback()
			s.Close()
			return nil, err
		}
		err = s.Commit()
		s.Close()
		return row, err
	}
	return nil, errors.New("could not allocate a free short code")
}
