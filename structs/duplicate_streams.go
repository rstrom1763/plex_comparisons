package structs

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type MovieStreams struct {
	DynamicRange string        `json:"dynamic_range,omitempty"`
	BitDepth     int           `json:"bit_depth,omitempty"`
	Audio        []AudioStream `json:"audio,omitempty"`
}

type AudioStream struct {
	Codec    string `json:"codec,omitempty"`
	Language string `json:"language,omitempty"`
	Channels int    `json:"channels,omitempty"`
}

// LoadDuplicateStreams fetches only the parts shown on Duplicates. Joining streams
// into the movie query would count each audio track as another copy of the file.
func LoadDuplicateStreams(db *sql.DB, groups [][]*Movie) error {
	if len(groups) == 0 {
		return nil
	}
	var hasStreams, hasColorTRC bool
	err := db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM pragma_table_info('media_streams')),
		       EXISTS (SELECT 1 FROM pragma_table_info('media_items') WHERE name = 'color_trc')`).
		Scan(&hasStreams, &hasColorTRC)
	if err != nil || (!hasStreams && !hasColorTRC) {
		return err
	}

	byPart := make(map[int64]*MovieStreams)
	var ids []int64
	for _, group := range groups {
		for _, movie := range group {
			ids = append(ids, movie.partID)
			byPart[movie.partID] = &MovieStreams{}
		}
	}
	// One SQLite parameter even for large libraries.
	parts, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if hasColorTRC {
		if err := loadColorTRC(db, string(parts), byPart); err != nil {
			return err
		}
	}
	if hasStreams {
		if err := loadPartStreams(db, string(parts), byPart); err != nil {
			return err
		}
	}
	for _, group := range groups {
		for _, movie := range group {
			movie.Streams = byPart[movie.partID]
		}
	}
	return nil
}

func loadColorTRC(db *sql.DB, parts string, byPart map[int64]*MovieStreams) error {
	rows, err := db.Query(`
		SELECT p.id, i.color_trc FROM media_parts p
		JOIN media_items i ON i.id = p.media_item_id
		WHERE p.id IN (SELECT value FROM json_each(?)) AND i.color_trc IS NOT NULL`, parts)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var trc string
		if err := rows.Scan(&id, &trc); err != nil {
			return err
		}
		byPart[id].DynamicRange = dynamicRange(trc)
	}
	return rows.Err()
}

func loadPartStreams(db *sql.DB, parts string, byPart map[int64]*MovieStreams) error {
	rows, err := db.Query(`
		SELECT media_part_id, stream_type_id, IFNULL(codec,''), IFNULL(language,''),
		       CAST(IFNULL(channels,0) AS INTEGER), IFNULL(extra_data,'')
		FROM media_streams
		WHERE media_part_id IN (SELECT value FROM json_each(?)) AND stream_type_id IN (1, 2)
		ORDER BY media_part_id, "index"`, parts)
	if err != nil {
		return err
	}
	defer rows.Close()
	var lastVideoPart *MovieStreams
	for rows.Next() {
		var id int64
		var kind int
		var audio AudioStream
		var extra string
		if err := rows.Scan(&id, &kind, &audio.Codec, &audio.Language, &audio.Channels, &extra); err != nil {
			return err
		}
		streams := byPart[id]
		if kind == 2 {
			streams.Audio = append(streams.Audio, audio)
		} else if streams != lastVideoPart {
			// Use the first video stream, not a later track or an audio bit depth.
			lastVideoPart = streams
			streams.readVideo(extra)
		}
	}
	return rows.Err()
}

func (s *MovieStreams) readVideo(extra string) {
	// Plex stores media analysis as JSON or, in older libraries, a query string.
	fields := make(map[string]string)
	if strings.HasPrefix(strings.TrimSpace(extra), "{") {
		var data map[string]any
		if json.Unmarshal([]byte(extra), &data) != nil {
			return
		}
		for key, value := range data {
			fields[strings.ToLower(key)] = fmt.Sprint(value)
		}
	} else {
		values, _ := url.ParseQuery(strings.TrimPrefix(extra, "?"))
		for key := range values {
			fields[strings.ToLower(key)] = values.Get(key)
		}
	}
	if depth, err := strconv.Atoi(fields["ma:bitdepth"]); err == nil && depth > 0 {
		s.BitDepth = depth
	}
	if dolbyVision, _ := strconv.ParseBool(fields["ma:dovipresent"]); dolbyVision {
		s.DynamicRange = "Dolby Vision"
	} else if dr := dynamicRange(fields["ma:colortrc"]); dr != "" {
		s.DynamicRange = dr
	}
}

func dynamicRange(trc string) string {
	switch strings.ToLower(strings.TrimSpace(trc)) {
	case "smpte2084":
		return "HDR (PQ)"
	case "arib-std-b67":
		return "HDR (HLG)"
	case "bt709", "smpte170m":
		return "SDR"
	default:
		return ""
	}
}
