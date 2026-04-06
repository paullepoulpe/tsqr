const el = document.createElement("div");
el.setAttribute("onclick", "alert(1)");
el.setAttribute("src", "evil.js");
el.setAttribute("class", "safe"); // should not flag
