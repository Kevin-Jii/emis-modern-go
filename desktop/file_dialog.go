package main

import "github.com/egoist/mygo"

type fileDialog interface {
	OpenExcel(title string) (string, error)
	SaveExcel(title, defaultName string) (string, error)
	OpenFile(title string) (string, error)
	SaveFile(title, defaultName string) (string, error)
}

type mygoFileDialog struct{}

func (mygoFileDialog) OpenExcel(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:   title,
		Filters: []mygo.FileFilter{{Name: "Excel 工作簿", Extensions: []string{"xlsx"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (mygoFileDialog) SaveExcel(title, defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       title,
		DefaultPath: defaultName,
		Filters:     []mygo.FileFilter{{Name: "Excel 工作簿", Extensions: []string{"xlsx"}}},
	})
}

func (mygoFileDialog) OpenFile(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (mygoFileDialog) SaveFile(title, defaultName string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{Title: title, DefaultPath: defaultName})
}
