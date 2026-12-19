// The dashboard statistics doughnuts (Statistics/PreviewUsers).
(() => {
  "use strict";
  const el = document.getElementById("chart-data");
  if (!el || !window.Chart) return;
  const data = JSON.parse(el.textContent);
  const colors = ["hsl(201, 100%, 67%)", "hsl(0, 100%, 70%)", "hsl(43, 100%, 67%)", "hsl(180, 48%, 52%)", "hsl(260, 100%, 70%)"];
  const doughnut = (id, labels, values, palette) => {
    const canvas = document.getElementById(id);
    if (!canvas) return;
    canvas.parentElement.querySelector(".canvas-container__skeleton-load")?.remove();
    new Chart(canvas.getContext("2d"), {
      type: "doughnut",
      options: { cutout: "40%" },
      data: {
        labels,
        datasets: [{ data: values, backgroundColor: palette, borderRadius: 8, borderWidth: 0, spacing: 4 }],
      },
    });
  };
  doughnut("chart-registrations", ["Registered", "Not Registered"], data.registrations, colors.slice(0, 2));
  doughnut("chart-roles", ["Students", "Professors", "Special Mentions", "Visitors"], data.roles,
    [colors[0], colors[1], colors[2], colors[4]]);
  doughnut("chart-authorities", ["Admins", "Assistant Admins", "Assistants To Admin", "Moderators", "Users"],
    data.authorities, colors);
})();
