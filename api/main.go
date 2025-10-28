package main

import (
	"archive/zip"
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
)

func main() {

	http.HandleFunc("/docxToJson", uploadHandler)
	log.Println("server started at localhost:8080")
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatal(err)
	}

}

func uploadHandler(writer http.ResponseWriter, request *http.Request) {
	err := request.ParseMultipartForm(20 << 20)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}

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
	defer func(dst *os.File) {
		err := dst.Close()
		if err != nil {

		}
	}(dst)

	// copy the content of the file
	_, err = io.Copy(dst, file)
	if err != nil {
		http.Error(writer, "Error saving the file", http.StatusInternalServerError)
		return
	}

	// Extract images
	extractImages(writer, "resources/uploaded/"+handler.Filename, "resources/images")
	defer func(dst *os.File) {
		err := dst.Close()
		if err != nil {
			http.Error(writer, "Unable to close the file", http.StatusInternalServerError)
		}
	}(dst)

	// xmlContent, err := getDocumentXML("resources/uploaded/" + handler.Filename)
	// os.WriteFile("resources/output/document.xml", []byte(xmlContent), 0644)
	// response, err := ExtractDocxData("resources/output/document.xml")

	docXML, relXML, _, err := extractXMLFiles("resources/uploaded/" + handler.Filename)
	if err != nil {
		panic(err)
	}
	defer func(docXML io.ReadCloser) {
		err := docXML.Close()
		if err != nil {
			http.Error(writer, "Unable to close the document", http.StatusInternalServerError)
		}
	}(docXML)
	defer func() {
		if relXML != nil {
			defer func(relXML io.ReadCloser) {
				err := relXML.Close()
				if err != nil {
					http.Error(writer, "Unable to close the document", http.StatusInternalServerError)
				}
			}(relXML)
		}
	}()
	relations := map[string]string{}
	if relXML != nil {
		relations = loadRelationships(relXML)
	}
	resp, err := parseDocumentXML2(docXML, relations)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%+v\n", resp)

	writer.Header().Set("Content-Type", "application/json")
	err = json.NewEncoder(writer).Encode(resp)
	if err != nil {
		return
	}
}

func extractImages(writer http.ResponseWriter, docxPath string, outputDir string) {

	// create an output directory if not exist
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatal(err)
	}

	// open the zip archive
	reader, err := zip.OpenReader(docxPath)
	if err != nil {
		log.Fatal(err)
	}
	defer func(reader *zip.ReadCloser) {
		err := reader.Close()
		if err != nil {
			http.Error(writer, "Unable to close the archive", http.StatusInternalServerError)
		}
	}(reader)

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
				err := rc.Close()
				if err != nil {
					return
				}
				log.Fatal(err)
			}

			//	copy bytes directly
			_, err = io.Copy(outFile, rc)
			err = rc.Close()
			if err != nil {
				return
			}
			err = outFile.Close()
			if err != nil {
				return
			}
		}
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
		err := r.Close()
		if err != nil {
			return nil, nil, "", err
		}
		return nil, nil, "", fmt.Errorf("document.xml not found")
	}
	return docXML, relXML, mediaBase, nil
}
func loadRelationships(relXML io.Reader) map[string]string {
	relationships := Relationships{}
	decoder := xml.NewDecoder(relXML)
	_ = decoder.Decode(&relationships)
	result := map[string]string{}
	for _, r := range relationships.Items {
		result[r.ID] = "word/" + r.Target
	}
	return result
}

func parseDocumentXML2(docXML io.Reader, relations map[string]string) (ResponseBody, error) {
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
				tableData := extractTableContent2(decoder, relations)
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
							ElementText:    strings.Join(tableData[i+2:i+4], " "),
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
						currentComp.ImageReference = relations[a.Value]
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

func extractTableContent2(decoder *xml.Decoder, rels map[string]string) []string {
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
				parseSdt(decoder, &data)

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
func parseSdt(decoder *xml.Decoder, collector *[]string) {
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
