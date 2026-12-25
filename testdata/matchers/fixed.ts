import { sanitize as clean } from "safe";
show("plain");
show(`plain`);
render(`dynamic ${x}`);
show(clean("safe"));
show((clean("grouped")));
render(clean(1));
render(blocked("bad"));
render(1);
function local(clean: Function) {
  render(clean("shadowed"));
}
