package structs

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	. "github.com/rstrom1763/plex_comparisons/constants"
	"github.com/rstrom1763/plex_comparisons/utils"
)

type Movie struct {
	partID         int64
	Title          string  `json:"title"`           // metadata_items.title
	ContentRating  string  `json:"rating"`          // metadata_items.content_rating
	Year           int     `json:"year"`            // metadata_items.year
	Genre          string  `json:"genre"`           // metadata_items.tags_genre (nullable)
	Library        string  `json:"library"`         // library_sections.name
	MediaType      string  `json:"media_type"`      // derived from library_sections.section_type
	File           string  `json:"file"`            // media_parts.file
	Hash           string  `json:"hash"`            // media_parts.hash
	Size           int64   `json:"size"`            // media_parts.size
	Duration       int64   `json:"duration"`        // media_parts.duration
	Container      string  `json:"container"`       // media_items.container
	Bitrate        int     `json:"bitrate"`         // media_items.bitrate
	VideoCodec     string  `json:"video_codec"`     // media_items.video_codec
	Height         int     `json:"height"`          // media_items.height
	Width          int     `json:"width"`           // media_items.width
	Resolution     string  `json:"resolution"`      // derived based on width
	AudioCodec     string  `json:"audio_codec"`     // media_items.audio_codec
	CriticRating   float64 `json:"critic_rating"`   // metadata_items.rating
	AudienceRating float64 `json:"audience_rating"` // metadata_items.audience_rating
	MetadataHash   string  `json:"metadata_hash"`   // metadata_items.hash
	QualityScore   float64 `json:"quality_score"`   // computed field

	Streams *MovieStreams `json:"streams,omitempty"` // loaded only for duplicates
}

func (m *Movie) GetTitle() string {
	return m.Title
}

func (m *Movie) GetYear() int {
	return m.Year
}

func (m *Movie) GetSizeBytes() int64 {
	return m.Size
}

func (m *Movie) ToCSV() string {
	fields := []string{
		m.Title,
		m.ContentRating,
		strconv.Itoa(m.Year),
		m.Genre,
		m.Library,
		m.MediaType,
		m.File,
		m.Hash,
		strconv.FormatInt(m.Size, 10),
		strconv.FormatInt(m.Duration, 10),
		m.Container,
		strconv.Itoa(m.Bitrate),
		m.VideoCodec,
		strconv.Itoa(m.Height),
		strconv.Itoa(m.Width),
		m.Resolution,
		m.AudioCodec,
		strconv.FormatFloat(m.CriticRating, 'f', 1, 64),
		strconv.FormatFloat(m.AudienceRating, 'f', 1, 64),
		m.MetadataHash,
		strconv.FormatFloat(m.QualityScore, 'f', 2, 64),
	}

	// Escape commas or quotes by wrapping each field in quotes if necessary
	for i, field := range fields {
		if strings.ContainsAny(field, `",`) {
			field = strings.ReplaceAll(field, `"`, `""`) // escape quotes
			fields[i] = `"` + field + `"`
		}
	}

	final := strings.Join(fields, ",")
	final += "\n"

	return final
}

func (m *Movie) CSVHeaders() string {
	return "title,rating,year,genre,library,media_type,file,hash,size,duration,container,bitrate,video_codec,height,width,resolution,audio_codec,critic_rating,audience_rating,metadata_hash,quality_score\n"
}

func (m *Movie) CalculateQualityScore() {
	// Base bitrate in kbps
	bitrate := float64(m.Bitrate)
	if bitrate <= 0 {
		m.QualityScore = 0
		return
	}

	// 1. Resolution Scaling with Diminishing Returns
	// Using a power function (exponent 0.7) to model that increasing resolution
	// requires more bitrate, but not linearly for perceived quality.
	sdPixels := 720.0 * 480.0
	currentPixels := float64(m.Width * m.Height)
	resolutionFactor := 1.0
	if currentPixels > 0 {
		resolutionFactor = math.Pow(currentPixels/sdPixels, 0.7)
	}

	// Calculate bitrate density (bits per relative pixel unit)
	score := bitrate / resolutionFactor

	// 2. Codec Efficiency Multipliers
	// HEVC is ~50% more efficient than H.264, AV1 is ~30% more efficient than HEVC.
	codecMultiplier := 1.0
	switch strings.ToLower(m.VideoCodec) {
	case "av1":
		codecMultiplier = 2.6 // Relative to H.264
	case "hevc", "h265", "x265":
		codecMultiplier = 2.0
	case "vp9":
		codecMultiplier = 1.8
	case "h264", "x264":
		codecMultiplier = 1.0
	case "vc1":
		codecMultiplier = 0.9
	case "mpeg4", "divx", "xvid":
		codecMultiplier = 0.7
	case "mpeg2video", "mpeg2":
		codecMultiplier = 0.6
	default:
		codecMultiplier = 1.0
	}
	score *= codecMultiplier

	// 3. Bit Depth Bonus
	// 10-bit color reduces banding and improves efficiency even for 8-bit content.
	// We can't always detect it from the codec name alone in Plex metadata,
	// but some containers or codec strings might imply it.
	// If the codec string contains "10", we give a 10% bonus.
	if strings.Contains(strings.ToLower(m.VideoCodec), "10") {
		score *= 1.1
	}

	// 4. Audio Quality Component (Small weight)
	// High-fidelity audio adds to the overall experience.
	audioBonus := 1.0
	switch strings.ToLower(m.AudioCodec) {
	case "dca", "dts", "dts-hd", "truehd", "flac":
		audioBonus = 1.1 // 10% bonus for lossless or high-end lossy
	case "ac3", "eac3", "aac":
		audioBonus = 1.05 // 5% bonus for standard lossy
	case "mp3", "vorbis", "opus":
		audioBonus = 1.0
	}
	score *= audioBonus

	// Final Scaling: Normalize to a range where a good 1080p HEVC encode
	// (e.g. 5Mbps) gets a score around 10.
	// Score = (5000 / (1920*1080 / 720*480)^0.7) * 2.0 * 1.05 = (5000 / 3.32) * 2.0 * 1.05 = 3162
	// So we divide by 300 to get ~10.
	m.QualityScore = math.Round(score/300*100) / 100
}

func GetMovies(db *sql.DB) ([]*Movie, error) {
	pathFrom := os.Getenv("PLEX_PATH_OVERRIDE_FROM")
	pathTo := os.Getenv("PLEX_PATH_OVERRIDE_TO")

	rows, err := db.Query(MOVIE_DUMP_QUERY)
	if err != nil {
		return nil, fmt.Errorf("could not query Movies: %w", err)
	}

	var (
		Title          string
		ContentRating  string
		Year           int
		Genre          string
		Library        string
		MediaType      string
		File           string
		Hash           string
		Size           int64
		Duration       int64
		Container      string
		Bitrate        int
		VideoCodec     string
		Height         int
		Width          int
		Resolution     string
		AudioCodec     string
		CriticRating   float64
		AudienceRating float64
		MetadataHash   string
		partID         int64
	)
	var movies []*Movie

	defer func(rows *sql.Rows) {
		_ = rows.Close()
	}(rows)

	for rows.Next() {
		err = rows.Scan(&Title, &ContentRating, &Year, &Genre, &Library, &MediaType, &File, &Hash, &Size, &Duration, &Container, &Bitrate, &VideoCodec, &Height, &Width, &Resolution, &AudioCodec, &CriticRating, &AudienceRating, &MetadataHash, &partID)
		if err != nil {
			return nil, fmt.Errorf("there was an error scanning the row: %w", err)
		}

		movie := Movie{
			partID:         partID,
			Title:          Title,
			ContentRating:  ContentRating,
			Year:           Year,
			Genre:          Genre,
			Library:        Library,
			MediaType:      MediaType,
			File:           utils.ReplacePathPrefix(File, pathFrom, pathTo),
			Hash:           Hash,
			Size:           Size,
			Duration:       Duration,
			Container:      Container,
			Bitrate:        Bitrate,
			VideoCodec:     VideoCodec,
			Height:         Height,
			Width:          Width,
			Resolution:     Resolution,
			AudioCodec:     AudioCodec,
			CriticRating:   math.Round(float64(CriticRating)*10) / 10,
			AudienceRating: math.Round(float64(AudienceRating)*10) / 10,
			MetadataHash:   MetadataHash,
		}
		movie.CalculateQualityScore()

		movies = append(movies, &movie)

	}
	return movies, rows.Err()
}

func GetMoviesFromCSVFile(path string) ([]*Movie, error) {

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("could not open csv file")
	}

	defer func(file *os.File) {
		_ = file.Close()
	}(file)

	csvReader := csv.NewReader(file)
	csvReader.FieldsPerRecord = 21

	var movies []*Movie
	row := 0

	for {
		record, err := csvReader.Read()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return nil, fmt.Errorf("csv read error on row %d: %w", row, err)
		}
		row++

		// Skip header row
		if row == 1 &&
			strings.EqualFold(strings.TrimSpace(record[0]), "title") &&
			strings.EqualFold(strings.TrimSpace(record[1]), "rating") {
			continue
		}

		trim := func(s string) string { return strings.TrimSpace(s) }

		atoi := func(s string) (int, error) {
			if s = trim(s); s == "" {
				return 0, nil
			}
			return strconv.Atoi(s)
		}
		atoi64 := func(s string) (int64, error) {
			if s = trim(s); s == "" {
				return 0, nil
			}
			return strconv.ParseInt(s, 10, 64)
		}

		atof := func(s string) (float64, error) {
			if s = trim(s); s == "" {
				return 0, nil
			}
			return strconv.ParseFloat(s, 64)
		}

		year, err := atoi(record[2])
		if err != nil {
			return nil, fmt.Errorf("invalid year on row %d: %w", row, err)
		}
		size, err := atoi64(record[8])
		if err != nil {
			return nil, fmt.Errorf("invalid size on row %d: %w", row, err)
		}
		duration, err := atoi64(record[9])
		if err != nil {
			return nil, fmt.Errorf("invalid duration on row %d: %w", row, err)
		}
		bitrate, err := atoi(record[11])
		if err != nil {
			return nil, fmt.Errorf("invalid bitrate on row %d: %w", row, err)
		}
		height, err := atoi(record[13])
		if err != nil {
			return nil, fmt.Errorf("invalid height on row %d: %w", row, err)
		}
		width, err := atoi(record[14])
		if err != nil {
			return nil, fmt.Errorf("invalid width on row %d: %w", row, err)
		}
		criticRating, err := atof(record[17])
		if err != nil {
			return nil, fmt.Errorf("invalid critic_rating on row %d: %w", row, err)
		}
		audienceRating, err := atof(record[18])
		if err != nil {
			return nil, fmt.Errorf("invalid audience_rating on row %d: %w", row, err)
		}

		qualityScore, err := atof(record[20])
		if err != nil {
			return nil, fmt.Errorf("invalid quality_score on row %d: %w", row, err)
		}

		movie := &Movie{
			Title:          trim(record[0]),
			ContentRating:  trim(record[1]),
			Year:           year,
			Genre:          trim(record[3]),
			Library:        trim(record[4]),
			MediaType:      trim(record[5]),
			File:           trim(record[6]),
			Hash:           trim(record[7]),
			Size:           size,
			Duration:       duration,
			Container:      trim(record[10]),
			Bitrate:        bitrate,
			VideoCodec:     trim(record[12]),
			Height:         height,
			Width:          width,
			Resolution:     trim(record[15]),
			AudioCodec:     trim(record[16]),
			CriticRating:   math.Round(criticRating*10) / 10,
			AudienceRating: math.Round(audienceRating*10) / 10,
			MetadataHash:   trim(record[19]),
			QualityScore:   qualityScore,
		}

		movies = append(movies, movie)
	}

	return movies, nil
}

// GetUniqueTitle Aggregates Title and Year to avoid issues with movies with same title
func (m *Movie) GetUniqueTitle() string {
	uniqueTitle := fmt.Sprintf("%s %s", m.Title, strconv.Itoa(m.Year))
	return uniqueTitle
}
