import { legacyUnsafeHtml } from "safevalues/unsafe/reviewed";
import { htmlSafeByReview } from "safevalues/unsafe/reviewed";

const html = legacyUnsafeHtml("<div>hello</div>");
const safe = htmlSafeByReview("<p>world</p>", { justification: "reviewed" });
