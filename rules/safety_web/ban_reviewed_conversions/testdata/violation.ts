import { htmlSafeByReview } from "safevalues/unsafe/reviewed";

const html = htmlSafeByReview("<p>world</p>", { justification: "reviewed" });
