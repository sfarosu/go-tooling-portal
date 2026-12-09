function initTimeConverterTimezone() {
  const timezoneSelect = document.getElementById('timezone-select');
  const timezoneLabel = document.getElementById('timezone-label');
  if (!timezoneSelect || !timezoneLabel) return;

  const fallbackTimezones = [
    'UTC',
    'America/Los_Angeles',
    'America/Denver',
    'America/Chicago',
    'America/New_York',
    'Europe/London',
    'Europe/Paris',
    'Asia/Kolkata',
    'Asia/Tokyo',
    'Australia/Sydney'
  ];
  let supportedTimezones = fallbackTimezones;
  if (typeof Intl.supportedValuesOf === 'function') {
    try {
      const availableTimezones = Intl.supportedValuesOf('timeZone');
      if (availableTimezones.length > 0) supportedTimezones = availableTimezones;
    } catch (error) {
      console.warn('Could not load the browser timezone list; using common timezones.', error);
    }
  }

  let browserTimezone = 'UTC';
  try {
    browserTimezone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch (error) {
    console.warn('Could not detect the browser timezone; using UTC.', error);
  }

  const timezones = new Set(['UTC', ...supportedTimezones, browserTimezone]);
  [...timezones].sort((first, second) => first.localeCompare(second)).forEach(timezone => {
    const option = document.createElement('option');
    option.value = timezone;
    option.textContent = timezone;
    timezoneSelect.appendChild(option);
  });

  timezoneLabel.textContent = browserTimezone;
  timezoneSelect.value = browserTimezone;

  const epochInput = document.getElementById('epochtime');
  const epochFormatSelect = document.getElementById('epochTimeFormat');
  const epochTimeHelp = document.getElementById('epoch-time-help');
  const epochFormats = {
    seconds: {
      pattern: '[0-9]{1,10}',
      title: 'Enter up to 10 digits for a seconds timestamp',
      help: 'Up to 10 digits for seconds'
    },
    millis: {
      pattern: '[0-9]{1,13}',
      title: 'Enter up to 13 digits for a milliseconds timestamp',
      help: 'Up to 13 digits for milliseconds'
    },
    micros: {
      pattern: '[0-9]{1,16}',
      title: 'Enter up to 16 digits for a microseconds timestamp',
      help: 'Up to 16 digits for microseconds'
    }
  };
  const updateEpochTimeFormat = (now = new Date()) => {
    if (!epochInput || !epochFormatSelect) return;

    const format = epochFormats[epochFormatSelect.value];
    if (!format) return;

    epochInput.pattern = format.pattern;
    epochInput.title = format.title;
    const precisionInput = document.getElementById('epoch-precision');
    if (precisionInput) precisionInput.value = epochFormatSelect.value;
    if (epochTimeHelp) epochTimeHelp.textContent = format.help;

    const nowInMilliseconds = now.getTime();
    const timestamp = {
      seconds: Math.floor(nowInMilliseconds / 1000),
      millis: nowInMilliseconds,
      micros: nowInMilliseconds * 1000
    }[epochFormatSelect.value];
    epochInput.value = timestamp.toString();
  };

  const humanTimeFieldIds = ['year', 'month', 'day', 'hour', 'minute', 'second', 'millisecond', 'microsecond'];
  const humanTimeFields = humanTimeFieldIds.map(id => document.getElementById(id)).filter(Boolean);
  let humanTimeEdited = false;
  humanTimeFields.forEach(field => {
    field.addEventListener('input', () => {
      humanTimeEdited = true;
    });
  });

  const updateHumanTimeToNow = (timezone, now = new Date()) => {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: timezone,
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
      second: 'numeric',
      hourCycle: 'h23'
    }).formatToParts(now);
    const values = Object.fromEntries(parts.map(part => [part.type, part.value]));
    const timeValues = {
      year: values.year,
      month: values.month,
      day: values.day,
      hour: values.hour,
      minute: values.minute,
      second: values.second,
      millisecond: now.getMilliseconds(),
      microsecond: 0
    };

    Object.entries(timeValues).forEach(([id, value]) => {
      const field = document.getElementById(id);
      if (field) field.value = value;
    });
  };

  const updateFormTimezones = () => {
    ['epoch-timezone', 'human-timezone'].forEach(id => {
      const timezoneInput = document.getElementById(id);
      if (timezoneInput) timezoneInput.value = timezoneSelect.value;
    });
    ['epoch-selected-timezone', 'human-selected-timezone'].forEach(id => {
      const timezoneDisplay = document.getElementById(id);
      if (timezoneDisplay) timezoneDisplay.textContent = timezoneSelect.value;
    });
    if (!humanTimeEdited) updateHumanTimeToNow(timezoneSelect.value, referenceTime);
  };

  let referenceTime = new Date();
  const updateCurrentTimestamps = (now = new Date()) => {
    referenceTime = epochFormatSelect?.value === 'seconds'
      ? new Date(Math.floor(now.getTime() / 1000) * 1000)
      : now;
    updateEpochTimeFormat(referenceTime);
    if (!humanTimeEdited) updateHumanTimeToNow(timezoneSelect.value, referenceTime);
  };

  if (epochFormatSelect) {
    epochFormatSelect.addEventListener('change', () => {
      updateCurrentTimestamps(new Date());
      ['epoch-result', 'human-result'].forEach(id => {
        const result = document.getElementById(id);
        if (result) result.replaceChildren();
      });
    });
  }

  timezoneSelect.addEventListener('change', () => {
    updateFormTimezones();
    ['epoch-result', 'human-result'].forEach(id => {
      const result = document.getElementById(id);
      if (result) result.replaceChildren();
    });
  });
  if (epochFormatSelect) updateCurrentTimestamps(referenceTime);
  updateFormTimezones();
}

function initTimeConverterRequestEncoding() {
  if (!document.body) return;

  document.body.addEventListener('htmx:configRequest', event => {
    const trigger = event.detail.elt;
    if (!trigger) return;
    const form = trigger instanceof HTMLFormElement ? trigger : trigger.closest('form');
    if (!form || !['epoch-to-human-form', 'human-to-epoch-form'].includes(form.id)) return;

    const parameters = event.detail.parameters;
    parameters.epochToHumanMode = form.id === 'epoch-to-human-form';
    parameters.humanToEpochMode = form.id === 'human-to-epoch-form';

    ['epochTime', 'year', 'month', 'day', 'hour', 'minute', 'second', 'millisecond', 'microsecond'].forEach(name => {
      parameters[name] = Number(parameters[name] || 0);
    });
  });
}

document.addEventListener('DOMContentLoaded', () => {
  initTimeConverterTimezone();
  initTimeConverterRequestEncoding();
});
