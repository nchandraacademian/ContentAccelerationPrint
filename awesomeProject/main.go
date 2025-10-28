package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"baliance.com/gooxml/document"
)

func main() {

	http.HandleFunc("/docxToJson", uploadHandler)
	log.Println("server started at localhost:8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}

}

func uploadHandler(writer http.ResponseWriter, request *http.Request) {
	request.ParseMultipartForm(20 << 20)

	// retrieve the docx file
	file, handler, err := request.FormFile("docxFile")
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}

	// save the file
	tempFilePath := "resources/uploaded/" + handler.Filename
	dst, err := os.Create(tempFilePath)
	if err != nil {
		http.Error(writer, "Unable to save the file", http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	// copy the content of the file
	_, err = io.Copy(dst, file)
	if err != nil {
		http.Error(writer, "Error saving the file", http.StatusInternalServerError)
		return
	}

	// Extract images
	extractImages("resources/uploaded/"+handler.Filename, "resources/images")
	defer file.Close()

	//xmlContent, err := getDocumentXML("resources/uploaded/" + handler.Filename)
	//os.WriteFile("resources/output/document.xml", []byte(xmlContent), 0644)
	//response, err := ExtractDocxData("resources/output/document.xml")

	docXML, relXML, _, err := extractXMLFiles("resources/uploaded/" + handler.Filename)
	if err != nil {
		panic(err)
	}
	defer docXML.Close()
	defer func() {
		if relXML != nil {
			relXML.Close()
		}
	}()
	rels := map[string]string{}
	if relXML != nil {
		rels = loadRelationships(relXML)
	}
	resp, err := parseDocumentXML2(docXML, rels)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%+v\n", resp)

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(resp)
}

func sendSampleResponseBody(writer http.ResponseWriter, request *http.Request) {
	responseBody := ResponseBody{
		LessonNumber: 01,
		Title:        "abhishek",
		NoOfPages:    2,
		LessonType:   "xyz",
		PageType:     "sdfsdf",
		SideColumn:   nil,
		Contents:     nil,
	}
	responseBody.SideColumn = append(responseBody.SideColumn, Components{
		ComponentName:  "reading_strategy",
		ElementHead:    "Reading Strategy",
		ElementText:    "<b>Key Ideas and Details</b>  As you read, use a graphic organizer like the one below to take notes.",
		ImageReference: "Output/image_0.png",
	})
	responseBody.Contents = append(responseBody.Contents, Content{Text: "The Civil Rights Act of 1964"})
	responseBody.Contents = append(responseBody.Contents, Content{
		Components: []Components{
			{
				ComponentName: "guiding_question_box",
				ElementHead:   "Guiding Question",
				ElementText:   "What were the causes and effects of the Civil Rights Act of 1964?",
			},
		},
	})
	responseBody.Contents = append(responseBody.Contents, Content{
		Text: "During the civil rights movement, the U.S. Congress passed two pieces of civil rights legislation before passing the historic Civil Rights Act of 1964...",
	})

	writer.Header().Set("Content-Type", "application/json")
	err := json.NewEncoder(writer).Encode(responseBody)
	if err != nil {
		log.Fatal(err)
	}
}

func getDocumentXML(docxPath string) (string, error) {
	// open the zip archive
	reader, err := zip.OpenReader(docxPath)
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()

	// Locate the main document part
	var documentFile *zip.File
	for _, f := range reader.File {
		if f.Name == "word/document.xml" {
			documentFile = f
			break
		}
	}

	if documentFile == nil {
		log.Fatal("word/document.xml not found in %s", docxPath)
	}

	// Open and read its content
	rc, err := documentFile.Open()
	if err != nil {
		return "", fmt.Errorf("failed to open document.xml: %w", err)
	}
	defer rc.Close()

	buf := new(bytes.Buffer)
	if _, err := io.Copy(buf, rc); err != nil {
		return "", fmt.Errorf("failed to read document.xml: %w", err)
	}

	return buf.String(), nil
}

// extractAllText reads all <w:t> and other text nodes recursively
func extractAllText(r io.Reader) (string, error) {
	decoder := xml.NewDecoder(r)
	var builder strings.Builder

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}

		switch el := token.(type) {
		case xml.CharData:
			// Collect text nodes (strip whitespace)
			text := strings.TrimSpace(string(el))
			if text != "" {
				builder.WriteString(text + " ")
			}
		}
	}
	return strings.TrimSpace(builder.String()), nil
}
func extractImages(docxPath string, outputDir string) {

	// create an output directory if not exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatal(err)
	}

	// open the zip archive
	reader, err := zip.OpenReader(docxPath)
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()

	for _, file := range reader.File {
		// Filter for image files by extension
		ext := strings.ToLower(filepath.Ext(file.Name))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".bmp" || ext == ".emf" || ext == ".wmf" {
			rc, err := file.Open()
			if err != nil {
				log.Fatal(err)
			}
			//	save to output folder
			outPath := filepath.Join(outputDir, filepath.Base(file.Name))
			outFile, err := os.Create(outPath)
			if err != nil {
				rc.Close()
				log.Fatal(err)
			}

			//	copy bytes directly
			_, err = io.Copy(outFile, rc)
			rc.Close()
			outFile.Close()
			if err != nil {
				log.Fatal(err)
			}
		}
	}
}
func createDocxFile(filePath string) {
	doc := document.New()
	para := doc.AddParagraph()
	run := para.AddRun()
	run.AddText(filePath)
	err := doc.SaveToFile("example.docx")
	if err != nil {
		log.Fatal(err)
	}
}

// ///////////////////////////////////////////////////////////////////////////////
func extractXMLFiles(docxPath string) (docXML, relXML io.ReadCloser, mediaBase string, err error) {
	r, err := zip.OpenReader(docxPath)
	if err != nil {
		return nil, nil, "", err
	}

	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			docXML = rc
		}
		if f.Name == "word/_rels/document.xml.rels" {
			rc, _ := f.Open()
			relXML = rc
		}
		if strings.HasPrefix(f.Name, "word/media/") {
			mediaBase = filepath.Dir(f.Name)
		}
	}

	if docXML == nil {
		r.Close()
		return nil, nil, "", fmt.Errorf("document.xml not found")
	}
	return docXML, relXML, mediaBase, nil
}
func loadRelationships(relXML io.Reader) map[string]string {
	rels := Relationships{}
	decoder := xml.NewDecoder(relXML)
	_ = decoder.Decode(&rels)
	result := map[string]string{}
	for _, r := range rels.Items {
		result[r.ID] = "word/" + r.Target
	}
	return result
}
func parseDocumentXML(docXML io.Reader, rels map[string]string) (ResponseBody, error) {
	resp := ResponseBody{
		SideColumn: []Components{},
		Contents:   []Content{},
	}
	decoder := xml.NewDecoder(docXML)

	var (
		textBuffer  strings.Builder
		currentComp *Components
		inComp      bool
	)

	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return resp, err
		}

		switch se := tok.(type) {
		case xml.StartElement:
			switch se.Name.Local {
			case "tbl":
				log.Println("abhishek: table found")
				data := extractTable(decoder, &se)
				// Handle side-column table {delete if not needed}
				if len(data) > 0 && strings.Contains(strings.ToLower(data[0]), "reading strategy") {
					comp := Components{
						ComponentName: "reading_strategy",
						ElementHead:   data[0],
						ElementText:   strings.Join(data[1:], " "),
					}
					resp.SideColumn = append(resp.SideColumn, comp)
					continue
				}

				// Handle metadata
				for i := 0; i < len(data)-1; i += 2 {
					label := strings.ToLower(data[i])
					val := data[i+1]
					switch {
					case strings.Contains(label, "lesson number"):
						resp.LessonNumber, _ = strconv.Atoi(val)
					case strings.Contains(label, "title"):
						resp.Title = val
					case strings.Contains(label, "no. of pages"):
						resp.NoOfPages, _ = strconv.Atoi(val)
					case strings.Contains(label, "lesson type"):
						resp.LessonType = val
					case strings.Contains(label, "page type"):
						resp.PageType = val
					}
				}

			case "sdt":
				inComp = true
				currentComp = &Components{}

			case "blip":
				log.Println("abhishek: blip found")
				for _, a := range se.Attr {
					if a.Name.Local == "embed" && currentComp != nil {
						currentComp.ImageReference = rels[a.Value]
					}
				}
			}

		case xml.EndElement:
			switch se.Name.Local {
			case "p":
				txt := strings.TrimSpace(textBuffer.String())
				if txt != "" {
					resp.Contents = append(resp.Contents, Content{Text: txt})
				}
				textBuffer.Reset()
			case "sdt":
				if inComp && currentComp != nil {
					resp.SideColumn = append(resp.SideColumn, *currentComp)
					currentComp = nil
				}
				inComp = false
			}

		case xml.CharData:
			txt := strings.TrimSpace(string(se))
			if txt == "" {
				continue
			}
			textBuffer.WriteString(txt + " ")

			if inComp && currentComp != nil {
				if currentComp.ElementHead == "" {
					currentComp.ElementHead = txt
				} else {
					currentComp.ElementText += txt + " "
				}
			}
		}
	}

	return resp, nil
}
func parseDocumentXML2(docXML io.Reader, rels map[string]string) (ResponseBody, error) {
	resp := ResponseBody{
		SideColumn: []Components{},
		Contents:   []Content{},
	}

	decoder := xml.NewDecoder(docXML)

	var (
		textBuffer  strings.Builder
		currentComp *Components
		inComp      bool
	)

	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return resp, err
		}

		switch se := tok.(type) {

		// ======================
		// START ELEMENT HANDLING
		// ======================
		case xml.StartElement:
			switch se.Name.Local {

			// ---------- TABLES ----------
			case "tbl":
				tableData := extractTableContent2(decoder, &se, rels)
				if len(tableData) == 0 {
					continue
				}

				// If table looks like metadata
				for i := 0; i < len(tableData)-1; i += 1 {
					log.Println("abhishek:", i, " ", tableData[i])
					label := strings.ToLower(tableData[i])
					val := tableData[i+1]

					switch {
					case strings.Contains(label, "lesson number"):
						resp.LessonNumber, _ = strconv.Atoi(val)
					case strings.Contains(label, "title"):
						resp.Title = val
					case strings.Contains(label, "no. of pages"):
						resp.NoOfPages, _ = strconv.Atoi(val)
					case strings.Contains(label, "lesson type"):
						resp.LessonType = val
					case strings.Contains(label, "page type"):
						resp.PageType = val
					case strings.Contains(label, "side column"):
						resp.SideColumn = append(resp.SideColumn, Components{
							ComponentName:  "reading_strategy",
							ElementHead:    tableData[i+1],
							ElementText:    strings.Join(tableData[i+2:i+3], " "),
							ImageReference: "resources/images" + tableData[i+4][11:],
						})
					case strings.Contains(label, "content"):
						resp.Contents = append(resp.Contents, Content{
							Text: tableData[i+1],
							Components: []Components{
								{
									ComponentName: tableData[i+2],
									ElementHead:   tableData[i+3],
									ElementText:   strings.Join(tableData[i+4:], " "),
								},
							},
						})
					}
				}

			// ---------- SDT (CONTENT CONTROL) ----------
			case "sdt":
				inComp = true
				currentComp = &Components{}

			// ---------- IMAGE EMBED ----------
			case "blip":
				for _, a := range se.Attr {
					if a.Name.Local == "embed" && currentComp != nil {
						currentComp.ImageReference = rels[a.Value]
					}
				}

			// ---------- TEXT NODE ----------
			case "t":
				// Read text manually to avoid skipping siblings
				var inner strings.Builder
				for {
					tok2, _ := decoder.Token()
					if end, ok := tok2.(xml.EndElement); ok && end.Name.Local == "t" {
						break
					}
					if data, ok := tok2.(xml.CharData); ok {
						txt := strings.TrimSpace(string(data))
						if txt != "" {
							inner.WriteString(txt + " ")
						}
					}
				}

				txt := strings.TrimSpace(inner.String())
				if txt != "" {
					if inComp && currentComp != nil {
						if currentComp.ElementHead == "" {
							currentComp.ElementHead = txt
						} else {
							currentComp.ElementText += txt + " "
						}
					} else {
						textBuffer.WriteString(txt + " ")
					}
				}
			}

		// ======================
		// END ELEMENT HANDLING
		// ======================
		case xml.EndElement:
			switch se.Name.Local {

			case "p":
				txt := strings.TrimSpace(textBuffer.String())
				if txt != "" {
					resp.Contents = append(resp.Contents, Content{Text: txt})
				}
				textBuffer.Reset()

			case "sdt":
				if inComp && currentComp != nil {
					resp.SideColumn = append(resp.SideColumn, *currentComp)
					currentComp = nil
				}
				inComp = false
			}
		}
	}

	return resp, nil
}

// returns all the content in string array
func extractTable(decoder *xml.Decoder, start *xml.StartElement) []string {
	var texts []string
	depth := 1
	for depth > 0 {
		tok, _ := decoder.Token()
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "tbl" {
				depth++
			}
			if t.Name.Local == "t" {
				var txt string
				_ = decoder.DecodeElement(&txt, &t)
				txt = strings.TrimSpace(txt)
				if txt != "" {
					texts = append(texts, txt)
				}
			}
			if t.Name.Local == "sdt" {
				//handle the component  control tag here
				log.Println("abhishek: sd found")
			}
		case xml.EndElement:
			if t.Name.Local == "tbl" {
				depth--
			}
		}
	}
	return texts
}
func extractTableContent2(decoder *xml.Decoder, start *xml.StartElement, rels map[string]string) []string {
	var data []string
	depth := 1

	for depth > 0 {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Println("error parsing table:", err)
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				depth++

			case "t":
				var text strings.Builder
				for {
					tok2, _ := decoder.Token()
					if end, ok := tok2.(xml.EndElement); ok && end.Name.Local == "t" {
						break
					}
					if dataNode, ok := tok2.(xml.CharData); ok {
						txt := strings.TrimSpace(string(dataNode))
						if txt != "" {
							text.WriteString(txt + " ")
						}
					}
				}
				val := strings.TrimSpace(text.String())
				if val != "" {
					data = append(data, val)
				}

			case "sdt":
				log.Println("found <sdt> inside table")
				parseSdt(decoder, &t, &data)

			case "blip":
				for _, a := range t.Attr {
					if a.Name.Local == "embed" {
						data = append(data, rels[a.Value])
					}
				}
			}

		case xml.EndElement:
			if t.Name.Local == "tbl" {
				depth--
			}
		}
	}
	return data
}
func parseSdt(decoder *xml.Decoder, start *xml.StartElement, collector *[]string) {
	depth := 1
	for depth > 0 {
		tok, _ := decoder.Token()
		switch tt := tok.(type) {
		case xml.StartElement:
			if tt.Name.Local == "sdt" {
				depth++
			}
			if tt.Name.Local == "t" {
				var txt string
				_ = decoder.DecodeElement(&txt, &tt)
				txt = strings.TrimSpace(txt)
				if txt != "" {
					*collector = append(*collector, txt)
				}
			}
		case xml.EndElement:
			if tt.Name.Local == "sdt" {
				depth--
			}
		}
	}
}
