import { sanitize as clean } from "safe";
render("plain");
render(`plain`);
render(`dynamic ${x}`);
render(clean("safe"));
render((clean("grouped")));
render(clean(1));
render(blocked("bad"));
render(1);
function local(clean: Function) {
  render(clean("shadowed"));
}
