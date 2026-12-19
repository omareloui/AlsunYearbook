// Google Analytics (production only; the id comes from GA_ID).
window.dataLayer = window.dataLayer || [];
function gtag() {
  dataLayer.push(arguments);
}
gtag("js", new Date());
gtag("config", JSON.parse(document.getElementById("ga-id").textContent));
