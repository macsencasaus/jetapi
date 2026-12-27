package sites

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/macsencasaus/jetapi/internal/scraper"
	"golang.org/x/net/html"
)

type JetPhotosResult struct {
	Reg    string            `json:"Reg"`
	Images []ImageAttributes `json:"Images"`
}

type ImageAttributes struct {
	Image        string `json:"Image"`
	Link         string `json:"Link"`
	Thumbnail    string `json:"Thumbnail"`
	DateTaken    string `json:"DateTaken"`
	DateUploaded string `json:"DateUploaded"`
	Location     string `json:"Location"`
	Photographer string `json:"Photographer"`
	Aircraft     string `json:"Aircraft"`
	Serial       string `json:"Serial"`
	Airline      string `json:"Airline"`
}

const jpHomeURL = "https://www.jetphotos.com"

func ScrapeJetPhotos(q *APIQueries) (*JetPhotosResult, error) {
	reg := q.Reg
	if q.Photos == 0 {
		return &JetPhotosResult{Reg: strings.ToUpper(reg)}, nil
	}

	URL := fmt.Sprintf("%s/search?keywords=%s&keywords-type=reg&keywords-contain=0", jpHomeURL, reg)
	b, err := scraper.FetchHTML(URL)
	if err != nil {
		return nil, jpError("scraping search URL", reg, URL, err)
	}

	defer b.Close()

	doc, err := html.Parse(b)
	if err != nil {
		return nil, jpError("parsing search page", reg, URL, err)
	}

	cards := findAll(doc, func(n *html.Node) bool { return attr(n, "data-photo") != "" })
	if len(cards) == 0 {
		return nil, jpError("scraping search results", reg, URL, fmt.Errorf("no photos found"))
	}
	if len(cards) > q.Photos {
		cards = cards[:q.Photos]
	}

	images := make([]ImageAttributes, len(cards))
	for i, card := range cards {
		images[i], err = parsePhotoCard(card)
		if err != nil {
			return nil, jpError("scraping photo card", reg, URL, err)
		}
	}

	return &JetPhotosResult{
		Images: images,
		Reg:    strings.ToUpper(reg),
	}, nil
}

func parsePhotoCard(card *html.Node) (ImageAttributes, error) {
	id := attr(card, "data-photo")

	imgs := findAll(card, isTag("img"))
	if len(imgs) == 0 || attr(imgs[0], "src") == "" {
		return ImageAttributes{}, fmt.Errorf("no thumbnail for photo %s", id)
	}
	thumbnail := attr(imgs[0], "src")

	image := ImageAttributes{
		Link:      fmt.Sprintf("%s/photo/%s", jpHomeURL, id),
		Thumbnail: thumbnail,
		Image:     strings.Replace(thumbnail, "/400/", "/full/", 1),
	}

	for _, li := range findAll(card, isTag("li")) {
		label, value, ok := strings.Cut(nodeText(li), ":")
		if !ok {
			continue
		}
		href := ""
		if links := findAll(li, isTag("a")); len(links) > 0 {
			value = nodeText(links[0])
			href = attr(links[0], "href")
		}
		value = strings.TrimSpace(value)

		switch strings.TrimSpace(label) {
		case "Airline":
			image.Airline = value
		case "Aircraft":
			image.Aircraft = value
		case "Serial #":
			image.Serial = value
		case "Photo date":
			image.DateTaken = formatJPDate(value)
		case "Accepted":
			image.DateUploaded = formatJPDate(value)
		case "Location":
			image.Location = jpLocation(value, href)
		case "By":
			image.Photographer = value
		}
	}

	return image, nil
}

func jpLocation(text, href string) string {
	if escaped, ok := strings.CutPrefix(href, "/airport/"); ok {
		if name, err := url.PathUnescape(escaped); err == nil {
			return name
		}
	}
	return text
}

func formatJPDate(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return t.Format("Jan 2, 2006")
}

func isTag(tag string) func(*html.Node) bool {
	return func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == tag }
}

func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if match(c) {
			found = append(found, c)
		}
		found = append(found, findAll(c, match)...)
	}
	return found
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(nodeText(c))
	}
	return sb.String()
}

func jpError(msg, reg, url string, err error) error {
	return fmt.Errorf("Error %s for %s at %s: %v", msg, reg, url, err)
}
