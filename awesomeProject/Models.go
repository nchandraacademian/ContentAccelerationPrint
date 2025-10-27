package main

type ResponseBody struct {
	LessonNumber int          `json:"lessonNumber"`
	Title        string       `json:"title"`
	NoOfPages    int          `json:"noOfPages"`
	LessonType   string       `json:"lessonType"`
	PageType     string       `json:"pageType"`
	SideColumn   []Components `json:"sideColumn"`
	Contents     []Content    `json:"contents"`
}

type Content struct {
	Text       string       `json:"text,omitempty"`
	Components []Components `json:"components,omitempty"`
}

type Components struct {
	ComponentName  string `json:"componentName"`
	ElementHead    string `json:"elHead"`
	ElementText    string `json:"elText"`
	ImageReference string `json:"imgRef"`
}

// Relationship relationships from document.xml.rels
type Relationship struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}
type Relationships struct {
	Items []Relationship `xml:"Relationship"`
}
