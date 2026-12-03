package workbench

import "net/http"

func trainHTTP(w http.ResponseWriter, r *http.Request) {
	var req trainRequest
	if !parse(w, r, &req) {
		return
	}
	out, failure := train(req)
	if failure != nil {
		reply(w, http.StatusUnprocessableEntity, failure)
		return
	}
	reply(w, http.StatusOK, out)
}

func verifyHTTP(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if !parse(w, r, &req) {
		return
	}
	out, err := verify(req)
	if err != nil {
		reply(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	reply(w, http.StatusOK, out)
}
