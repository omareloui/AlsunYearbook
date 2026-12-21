// The dashboard statistics doughnuts (Statistics/PreviewUsers).
(() => {
  "use strict";
  const el = document.getElementById("chart-data");
  if (!el || !window.Chart) return;
  const data = JSON.parse(el.textContent);
  // Rojo y gualda (Chart.js can't read CSS vars): rojo, gualda, ink, rojo-deep, gualda-soft.
  const colors = ["#c60c1e", "#ffc300", "#191515", "#8f0a17", "#ffde70"];
  const ink = "#191515";
  Chart.defaults.color = ink;
  Chart.defaults.font.family = "Raleway, sans-serif";
  Chart.defaults.font.weight = "700";
  Chart.defaults.plugins.legend.labels.boxWidth = 14;
  Chart.defaults.plugins.legend.labels.padding = 12;
  const doughnut = (id, labels, values, palette) => {
    const canvas = document.getElementById(id);
    if (!canvas) return;
    canvas.parentElement.querySelector(".canvas-container__skeleton-load")?.remove();
    new Chart(canvas.getContext("2d"), {
      type: "doughnut",
      options: { cutout: "40%", maintainAspectRatio: false },
      data: {
        labels,
        datasets: [{ data: values, backgroundColor: palette, borderColor: ink, borderWidth: 3, borderRadius: 0, spacing: 0 }],
      },
    });
  };
  doughnut("chart-registrations", ["Registered", "Not Registered"], data.registrations, colors.slice(0, 2));
  doughnut("chart-roles", ["Students", "Professors", "Special Mentions", "Visitors"], data.roles,
    [colors[0], colors[1], colors[4], colors[2]]);
  doughnut("chart-authorities", ["Admins", "Assistant Admins", "Assistants To Admin", "Moderators", "Users"],
    data.authorities, colors);
})();
