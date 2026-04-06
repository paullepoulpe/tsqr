setTimeout("alert(1)", 1000);
setInterval("doSomething()", 500);
setTimeout(function() {}, 100); // should not flag
