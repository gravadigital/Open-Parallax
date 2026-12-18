import { apiRequest, downloadFile, fetchFile, ApiError } from "../config/api";
import * as fs from "fs";
import * as path from "path";
import {
  EventService,
  UserService,
  DistributedVotingService,
  AttachmentService,
  VoteDraftService,
  NotificationService,
  GoogleAuthService,
  InvitationService,
  neutralFilename,
  extensionForMime,
} from "./api";
import { VotingConfiguration } from "../types";
import { VotingConfigPreview } from "../domain/voting";
import { API_CONFIG } from "../config/api";

jest.mock("../config/api", () => ({
  ...jest.requireActual("../config/api"),
  apiRequest: jest.fn(),
  downloadFile: jest.fn(),
  fetchFile: jest.fn(),
}));

const mockedApiRequest = apiRequest as jest.MockedFunction<typeof apiRequest>;
const mockedDownloadFile = downloadFile as jest.MockedFunction<typeof downloadFile>;
const mockedFetchFile = fetchFile as jest.MockedFunction<typeof fetchFile>;

describe("EventService.listEvents", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("arma la query solo con valores (TS-1)", async () => {
    mockedApiRequest.mockResolvedValue({ data: [] });
    await EventService.listEvents({ q: "  afiche ", stage: "participation", page: 2, limit: 10 });
    expect(mockedApiRequest).toHaveBeenLastCalledWith(
      "/api/v1/events?q=afiche&stage=participation&page=2&limit=10"
    );
    await EventService.listEvents({ q: "", page: 1 });
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events?page=1");
  });

  it("[EXP-01] sends the category filter", async () => {
    mockedApiRequest.mockResolvedValue({ data: [], pagination: {}, stage_counts: {} });
    await EventService.listEvents({ category: "science", page: 1 });
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events?category=science&page=1");
  });

  it("[782-AC-01] an event without a known category is listed as other", async () => {
    mockedApiRequest.mockResolvedValue({
      data: [{ id: "e-1", name: "Viejo", stage: "results", participant_ids: [] }, { id: "e-2", name: "Raro", stage: "results", participant_ids: [], category: "sports" }],
      pagination: {},
      stage_counts: {},
    });
    const result = await EventService.listEvents({});
    expect(result.items.map((e) => e.category)).toEqual(["other", "other"]);
  });

  it("mapea la respuesta (TS-2)", async () => {
    mockedApiRequest.mockResolvedValue({
      data: [
        {
          id: "e-1", name: "Concurso de afiches", description: "x", stage: "participation",
          author_id: "u-9", max_participants: 20, participants_count: 12, participant_ids: ["u-2"],
          participation_estimated_end_date: "2026-10-10", voting_estimated_end_date: null,
          is_paused: false, is_cancelled: false, created_at: "2026-09-28T12:00:00Z",
          start_date: "2026-10-01", organizer: "Club de Diseño", category: "arts",
        },
      ],
      pagination: { page: 1, limit: 10, total: 1, total_pages: 1 },
      filters: { stage: "" },
      stage_counts: { participation: 4, voting: 2, results: 2 },
    });
    const result = await EventService.listEvents({});
    expect(result).toEqual({
      items: [
        {
          id: "e-1", name: "Concurso de afiches", description: "x", stage: "participation",
          author_id: "u-9", max_participants: 20, participants_count: 12, participant_ids: ["u-2"],
          participation_estimated_end_date: "2026-10-10", voting_estimated_end_date: null,
          is_paused: false, is_cancelled: false, created_at: "2026-09-28T12:00:00Z",
          visibility: "public", organizer: "Club de Diseño", category: "arts",
        },
      ],
      pagination: { page: 1, limit: 10, total: 1, totalPages: 1 },
      stageCounts: { participation: 4, voting: 2, results: 2 },
    });
  });

  it("relanza el error de red sin fabricar eventos (TS-3)", async () => {
    mockedApiRequest.mockRejectedValueOnce(new Error("Failed to fetch"));
    await expect(EventService.listEvents({})).rejects.toThrow("Failed to fetch");
  });

  it("rechaza una respuesta sin lista en vez de devolver vacío", async () => {
    mockedApiRequest.mockResolvedValueOnce({});
    await expect(EventService.listEvents({})).rejects.toThrow("Invalid response");
  });
});

describe("UserService.getMyEvents", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("pide scope=all y mapea (TS-4)", async () => {
    mockedApiRequest.mockResolvedValue({
      data: [
        {
          id: "e-3", name: "Feria", title: "Feria", description: "", stage: "creation",
          role: "creator", my_status: null, max_participants: 30, participants_count: 0,
          participation_estimated_end_date: null, voting_estimated_end_date: null,
          is_paused: false, is_cancelled: false, author_id: "u-1", created_at: "2026-10-01T09:00:00Z",
          organizer: "Ana",
        },
      ],
    });
    const result = await UserService.getMyEvents("u-1");
    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/users/u-1/events?scope=all");
    expect(result).toEqual([
      {
        id: "e-3", name: "Feria", description: "", stage: "creation", role: "creator",
        my_status: null, max_participants: 30, participants_count: 0,
        participation_estimated_end_date: null, voting_estimated_end_date: null,
        is_paused: false, is_cancelled: false, author_id: "u-1", created_at: "2026-10-01T09:00:00Z",
        visibility: "public", organizer: "Ana", category: "other",
      },
    ]);
  });
});

describe("EventService.getEventById", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("relanza el error de red sin devolver el evento fabricado, aunque el id coincida con el fallback demo (TS-9)", async () => {
    mockedApiRequest.mockRejectedValueOnce(new Error("Failed to fetch"));

    await expect(
      EventService.getEventById("68a94135-77f9-42a8-9b43-fea50d6ca524")
    ).rejects.toThrow("Failed to fetch");
  });

  it("sigue devolviendo null en respuesta vacía real (TS-10)", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: null });

    const result = await EventService.getEventById("id-valido");

    expect(result).toBeNull();
  });
});

describe("UserService.getUserEvents", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("relanza el error de red en vez de devolver [] silencioso (TS-11)", async () => {
    mockedApiRequest.mockRejectedValueOnce(new Error("Failed to fetch"));

    await expect(UserService.getUserEvents("user-1")).rejects.toThrow("Failed to fetch");
  });

  it("sigue devolviendo [] en lista vacía real (TS-12)", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: [] });

    const result = await UserService.getUserEvents("user-1");

    expect(result).toEqual([]);
  });
});

describe("DistributedVotingService.getParticipantAssignment", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("desenvuelve el payload anónimo (TS-5)", async () => {
    const assignment = {
      id: "a1",
      event_id: "e1",
      is_completed: false,
      completed_at: null,
      attachments: [
        { id: "f1", label: "Propuesta 1", mime_type: "application/pdf", file_size: 1048576, description: "Mi propuesta de logo" },
      ],
    };
    mockedApiRequest.mockResolvedValueOnce({
      assignment,
      event_name: "Concurso de logos",
      participant_id: "p1",
    });

    const result = await DistributedVotingService.getParticipantAssignment("e1", "p1");

    expect(result).toEqual(assignment);
    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/events/e1/participants/p1/assignment");
  });

  it("devuelve null con NO_ASSIGNMENT (TS-6)", async () => {
    mockedApiRequest.mockRejectedValueOnce(
      Object.assign(new Error("Participant has no assignment in this event"), {
        status: 404,
        code: "NO_ASSIGNMENT",
      })
    );

    await expect(DistributedVotingService.getParticipantAssignment("e1", "p1")).resolves.toBeNull();
  });

  it("relanza otros errores (TS-7)", async () => {
    mockedApiRequest.mockRejectedValueOnce(
      Object.assign(new Error("Event not found"), { status: 404 })
    );

    await expect(DistributedVotingService.getParticipantAssignment("e1", "p1")).rejects.toThrow(
      "Event not found"
    );
  });
});

describe("neutralFilename", () => {
  it("usa la extensión del MIME conocido (TS-8)", () => {
    expect(neutralFilename(2, "application/pdf")).toBe("propuesta-2.pdf");
    expect(
      neutralFilename(1, "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
    ).toBe("propuesta-1.docx");
    expect(neutralFilename(3, "image/jpeg")).toBe("propuesta-3.jpg");
    expect(extensionForMime("text/plain")).toBe("txt");
  });

  it("usa bin fuera del mapa (TS-9)", () => {
    expect(neutralFilename(3, "application/zip")).toBe("propuesta-3.bin");
  });
});

describe("AttachmentService.openAssignedAttachment (S-017)", () => {
  const originalCreate = window.URL.createObjectURL;
  const originalRevoke = window.URL.revokeObjectURL;

  beforeEach(() => {
    jest.useFakeTimers();
    window.URL.createObjectURL = jest.fn(() => "blob:neutral");
    window.URL.revokeObjectURL = jest.fn();
    mockedFetchFile.mockReset();
  });

  afterEach(() => {
    jest.useRealTimers();
    window.URL.createObjectURL = originalCreate;
    window.URL.revokeObjectURL = originalRevoke;
  });

  it("TS-19 navega la pestaña abierta al blob", async () => {
    mockedFetchFile.mockResolvedValueOnce(new Blob(["x"], { type: "application/pdf" }));
    const target = { location: { href: "" }, close: jest.fn() } as unknown as Window;

    await AttachmentService.openAssignedAttachment("f1", 1, "application/pdf", target);

    expect(mockedFetchFile).toHaveBeenCalledWith("/api/v1/attachments/f1/download");
    expect(target.location.href).toBe("blob:neutral");
    expect(target.close).not.toHaveBeenCalled();
    jest.advanceTimersByTime(60_000);
    expect(window.URL.revokeObjectURL).toHaveBeenCalledWith("blob:neutral");
  });

  it("TS-20 sin pestaña descarga con nombre neutro", async () => {
    mockedFetchFile.mockResolvedValueOnce(new Blob(["x"], { type: "application/pdf" }));
    const clicked: string[] = [];
    const click = jest
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(function (this: HTMLAnchorElement) {
        clicked.push(this.download);
      });

    await AttachmentService.openAssignedAttachment("f1", 1, "application/pdf", null);

    expect(clicked).toEqual(["propuesta-1.pdf"]);
    click.mockRestore();
  });

  it("TS-21 si falla cierra la pestaña y relanza", async () => {
    const error = new ApiError({ status: 404, body: { error: "nf" } });
    mockedFetchFile.mockRejectedValueOnce(error);
    const target = { location: { href: "" }, close: jest.fn() } as unknown as Window;

    await expect(
      AttachmentService.openAssignedAttachment("f1", 1, "application/pdf", target)
    ).rejects.toBe(error);
    expect(target.close).toHaveBeenCalled();
  });
});

describe("DistributedVotingService.submitRankingVotes (S-017)", () => {
  it("devuelve replaced de la api", async () => {
    mockedApiRequest.mockResolvedValueOnce({ message: "ok", replaced: true });
    const result = await DistributedVotingService.submitRankingVotes("e1", "p1", "a1", [
      { attachment_id: "f1", rank: 1 },
    ]);
    expect(result).toEqual({ replaced: true });
  });

  it("replaced es false si la api no lo trae", async () => {
    mockedApiRequest.mockResolvedValueOnce({ message: "ok" });
    const result = await DistributedVotingService.submitRankingVotes("e1", "p1", "a1", []);
    expect(result).toEqual({ replaced: false });
  });
});

describe("VoteDraftService.getDraft (S-017)", () => {
  it.each(["DRAFT_NOT_FOUND", "ASSIGNMENT_NOT_FOUND"])("devuelve null ante %s", async (code) => {
    mockedApiRequest.mockRejectedValueOnce(new ApiError({ status: 404, body: { error: "x", code } }));
    await expect(VoteDraftService.getDraft("e1", "p1")).resolves.toBeNull();
  });

  it("relanza DRAFT_GET_ERROR", async () => {
    const error = new ApiError({ status: 500, body: { error: "x", code: "DRAFT_GET_ERROR" } });
    mockedApiRequest.mockRejectedValueOnce(error);
    await expect(VoteDraftService.getDraft("e1", "p1")).rejects.toBe(error);
  });
});

const detail = {
  id: "e-1", name: "Concurso de afiches", description: "Diseña el afiche del festival",
  stage: "participation", author_id: "u-1", organizer: "Club de Diseño", max_participants: 15,
  participant_ids: ["u-2"], participants_count: 1, is_paused: false, is_cancelled: false,
  start_date: "2026-10-06", end_date: "2026-10-07", participation_estimated_end_date: "2026-10-20",
  voting_estimated_end_date: null, created_at: "2026-10-05T12:00:00Z", updated_at: "2026-10-05T13:00:00Z",
  attachment_count: 0,
};

describe("EventService.createEvent / updateEvent (S-014)", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("crea el evento con la fecha automática y devuelve el id (TS-14)", async () => {
    const log = jest.spyOn(console, "log").mockImplementation(() => undefined);
    mockedApiRequest.mockResolvedValue({ event: { id: "e-9" }, code: "EVENT_CREATED" });
    const result = await EventService.createEvent(
      { name: "Concurso de afiches", description: "Diseña el afiche del festival", organizer: "Club de Diseño", max_participants: 20, cover_color: "lavender", category: "science" },
      new Date(2026, 9, 5)
    );
    expect(mockedApiRequest).toHaveBeenCalledTimes(1);
    const [url, options] = mockedApiRequest.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/events");
    expect(options.method).toBe("POST");
    expect(options.body).toBe(
      '{"name":"Concurso de afiches","description":"Diseña el afiche del festival","organizer":"Club de Diseño","max_participants":20,"cover_color":"lavender","category":"science","start_date":"2026-10-06","end_date":"2026-10-07"}'
    );
    expect(result).toEqual({ id: "e-9" });
    expect(log).not.toHaveBeenCalled();
    log.mockRestore();
  });

  it("relanza el error de nombre duplicado (TS-15)", async () => {
    jest.spyOn(console, "error").mockImplementation(() => undefined);
    const error = new ApiError({ status: 409, body: { error: "An event with this name already exists", code: "DUPLICATE_EVENT_NAME" } });
    mockedApiRequest.mockRejectedValue(error);
    await expect(
      EventService.createEvent({ name: "x", description: "y", organizer: "", max_participants: 20, cover_color: "lavender", category: "other" })
    ).rejects.toMatchObject({ status: 409, code: "DUPLICATE_EVENT_NAME" });
  });

  it("edita solo un campo y mapea el evento (TS-16)", async () => {
    mockedApiRequest.mockResolvedValue({ data: detail, code: "EVENT_UPDATED" });
    const event = await EventService.updateEvent("e-1", { max_participants: 15 });
    const [url, options] = mockedApiRequest.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/events/e-1");
    expect(options.method).toBe("PATCH");
    expect(options.body).toBe('{"max_participants":15}');
    expect(event).toMatchObject({
      id: "e-1", title: "Concurso de afiches", organizer: "Club de Diseño", max_participants: 15,
      participant_ids: ["u-2"], stage: "participation", creator_id: "u-1",
    });
  });

  it("relanza el error del PATCH con sus extras (TS-17)", async () => {
    const error = new ApiError({ status: 400, body: { error: "x", code: "MAX_PARTICIPANTS_BELOW_REGISTERED", current_count: 12 } });
    mockedApiRequest.mockRejectedValue(error);
    await expect(EventService.updateEvent("e-1", { max_participants: 3 })).rejects.toMatchObject({
      status: 400, code: "MAX_PARTICIPANTS_BELOW_REGISTERED", details: { current_count: 12 },
    });
  });

  it("no fabrica el organizador (TS-18)", async () => {
    mockedApiRequest.mockResolvedValue({ data: { ...detail, organizer: undefined } });
    const event = await EventService.getEventById("e-1");
    expect(event?.organizer).toBe("");
    const source = fs.readFileSync(path.join(__dirname, "api.ts"), "utf-8");
    expect(source).not.toContain("Organizador por determinar");
  });
});

describe("S-015 · servicios del detalle", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("TS-15 mapea la respuesta de la subida a Attachment", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: {
        id: "a-7",
        filename: "propuesta.pdf",
        size: 2516582,
        mime_type: "application/pdf",
        description: "Versión final",
        participant: "Ana Pérez",
        uploaded_at: "2026-10-05T13:00:00Z",
      },
      code: "UPLOAD_SUCCESS",
    });
    const pdf = new File(["x"], "propuesta.pdf", { type: "application/pdf" });

    const result = await AttachmentService.uploadAttachment("e-1", "u-1", pdf, "Versión final");

    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/events/e-1/participant/u-1/attachment");
    expect(options?.method).toBe("POST");
    const body = options?.body as FormData;
    expect(body.get("file")).toBe(pdf);
    expect(body.get("description")).toBe("Versión final");
    expect(result).toEqual({
      id: "a-7",
      event_id: "e-1",
      participant_id: "u-1",
      original_name: "propuesta.pdf",
      file_size: 2516582,
      mime_type: "application/pdf",
      description: "Versión final",
      uploaded_at: "2026-10-05T13:00:00Z",
      stored_name: "",
    });
  });

  it("[INS-13] a file the browser gives no type is uploaded declaring the type of its extension", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: {
        id: "a-8",
        filename: "propuesta.docx",
        size: 1,
        mime_type: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        uploaded_at: "2026-10-05T13:00:00Z",
      },
    });
    const docx = new File(["x"], "propuesta.docx", { type: "" });

    await AttachmentService.uploadAttachment("e-1", "u-1", docx);

    const body = mockedApiRequest.mock.calls[0][1]?.body as FormData;
    const sent = body.get("file") as File;
    expect(sent.name).toBe("propuesta.docx");
    expect(sent.type).toBe("application/vnd.openxmlformats-officedocument.wordprocessingml.document");
  });

  it("[INS-04] TS-16 getParticipants devuelve solo participantes con su fecha de inscripción en el evento", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: {
        event: { id: "e-1", name: "Concurso de afiches", stage: "participation" },
        participants: [
          { id: "u-9", name: "Org", email: "o@x.com", role: "creator", created_at: "2026-10-01T10:00:00Z", registered_at: "2026-10-01T10:00:00Z" },
          { id: "u-2", name: "Bruno Ríos", email: "b@x.com", role: "participant", created_at: "2026-09-01T10:00:00Z", registered_at: "2026-10-02T10:00:00Z" },
        ],
      },
      count: 2,
    });

    const result = await EventService.getParticipants("e-1");

    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/events/e-1/participants");
    expect(result).toEqual([
      { id: "u-2", name: "Bruno Ríos", email: "b@x.com", role: "participant", created_at: "2026-09-01T10:00:00Z", registered_at: "2026-10-02T10:00:00Z" },
    ]);
  });

  it("[INS-01] TS-17 la inscripción va con la sesión y sin nombre ni email, sin console.log", async () => {
    const log = jest.spyOn(console, "log").mockImplementation(() => undefined);
    mockedApiRequest.mockResolvedValueOnce({ data: {}, code: "PARTICIPANT_REGISTERED" });

    await EventService.registerForEvent("e-1");

    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/events/e-1/register");
    expect(options?.method).toBe("POST");
    expect(options?.body).toBeUndefined();
    expect(log).not.toHaveBeenCalled();
    log.mockRestore();
  });

  it("TS-18 resultados no calculados rechaza con code RESULTS_NOT_CALCULATED", async () => {
    mockedApiRequest.mockRejectedValueOnce(
      new ApiError({ status: 404, body: { error: "RESULTS_NOT_CALCULATED", message: "x" } })
    );
    jest.spyOn(console, "error").mockImplementation(() => undefined);

    await expect(DistributedVotingService.getDistributedResults("e-1")).rejects.toMatchObject({
      status: 404,
      code: "RESULTS_NOT_CALCULATED",
    });
  });

  it("TS-19 no quedan metadatos de compartir en el servicio", () => {
    const source = fs.readFileSync(path.join(__dirname, "api.ts"), "utf8");
    expect(source).not.toContain("getShareable" + "EventInfo");
  });
});


describe("S-016 · servicios de gestión (Task 2)", () => {
  const config: VotingConfiguration = {
    id: "c-1",
    event_id: "e-1",
    attachments_per_evaluator: 2,
    quality_good_threshold: 0.6,
    quality_bad_threshold: 0.3,
    adjustment_magnitude: 3,
    min_evaluations_per_file: 2,
  };

  beforeEach(() => {
    jest.spyOn(console, "log").mockImplementation(() => undefined);
    jest.spyOn(console, "error").mockImplementation(() => undefined);
  });

  afterEach(() => {
    jest.restoreAllMocks();
    jest.clearAllMocks();
  });

  it("TS-15 abrir inscripción manda solo stage y fecha", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: { id: "e-1", stage: "participation", participation_estimated_end_date: "2026-10-12" },
      code: "STAGE_UPDATED",
      transition: { from: "creation", to: "participation" },
    });

    const result = await EventService.updateEventStage("e-1", "participation", "2026-10-12");

    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/events/e-1/stage");
    expect(options?.method).toBe("PATCH");
    expect(options?.body).toBe('{"stage":"participation","estimated_end_date":"2026-10-12"}');
    expect(result).toEqual({ stage: "participation" });
  });

  it("TS-16 [VOT-02] abrir votación en una sola llamada con voting_config y la exigencia", async () => {
    const input = {
      attachments_per_evaluator: 2,
      min_evaluations_per_file: 2,
      adjustment_magnitude: 3,
      quality_level: "strict" as const,
    };
    mockedApiRequest.mockResolvedValueOnce({
      data: { stage: "voting" },
      voting: { configuration: config, assignments_count: 3, total_attachments: 3 },
    });

    const result = await EventService.updateEventStage("e-1", "voting", "2026-10-12", input);

    expect(mockedApiRequest).toHaveBeenCalledTimes(1);
    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/events/e-1/stage");
    expect(options?.method).toBe("PATCH");
    expect(JSON.parse(options?.body as string)).toEqual({
      stage: "voting",
      estimated_end_date: "2026-10-12",
      voting_config: input,
    });
    expect(result).toEqual({
      stage: "voting",
      voting: { configuration: config, assignments_count: 3, total_attachments: 3 },
    });
  });

  it("TS-17 publicar manda solo stage", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: { stage: "results" } });

    await EventService.updateEventStage("e-1", "results");

    expect(mockedApiRequest.mock.calls[0][1]?.body).toBe('{"stage":"results"}');
  });

  it("TS-18 propaga el ApiError con code", async () => {
    mockedApiRequest.mockRejectedValueOnce(
      new ApiError({ status: 500, body: { error: "x", code: "VOTING_SETUP_ERROR" } })
    );

    await expect(
      EventService.updateEventStage("e-1", "voting", "2026-10-12", { attachments_per_evaluator: 2 })
    ).rejects.toMatchObject({ status: 500, code: "VOTING_SETUP_ERROR" });
  });

  it("updateEstimatedEndDate no escribe en consola", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: { event_id: "e-1", stage: "voting", estimated_end_date: "2026-10-20", previous_date: "" },
      code: "ESTIMATED_DATE_UPDATED",
    });

    await EventService.updateEstimatedEndDate("e-1", "voting", "2026-10-20");

    expect(console.log).not.toHaveBeenCalled();
  });

  it("TS-19 vista previa del reparto", async () => {
    const preview: VotingConfigPreview = {
      participants_count: 4,
      participants_with_proposal: 3,
      can_open_voting: true,
      min_m: 2,
      max_m: 2,
      recommended_m: 2,
      max_adjustment_magnitude: 1,
      recommended_adjustment_by_m: { "2": 1 },
      quality_levels: ["flexible", "balanced", "strict"],
      defaults: { quality_level: "balanced", adjustment_magnitude: 1 },
    };
    mockedApiRequest.mockResolvedValueOnce({ data: preview });

    const result = await DistributedVotingService.getVotingConfigPreview("e-1");

    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/events/e-1/voting-config/preview");
    expect(result).toEqual(preview);
  });

  it("TS-20 configuración aplicada: datos, null en CONFIG_NOT_FOUND, relanza el resto", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: config });
    await expect(DistributedVotingService.getVotingConfig("e-1")).resolves.toEqual(config);
    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/events/e-1/voting-config");

    mockedApiRequest.mockRejectedValueOnce(
      new ApiError({ status: 404, body: { error: "x", code: "CONFIG_NOT_FOUND" } })
    );
    await expect(DistributedVotingService.getVotingConfig("e-1")).resolves.toBeNull();

    mockedApiRequest.mockRejectedValueOnce(
      new ApiError({ status: 500, body: { error: "x", code: "CONFIG_LOOKUP_ERROR" } })
    );
    await expect(DistributedVotingService.getVotingConfig("e-1")).rejects.toMatchObject({
      status: 500,
      code: "CONFIG_LOOKUP_ERROR",
    });
  });

  it("TS-21 recordatorio", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: { type: "file", recipients_count: 1 },
      message: "x",
      code: "REMINDER_SENT",
    });

    const result = await EventService.sendReminder("e-1", "file");

    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/events/e-1/reminders");
    expect(options?.method).toBe("POST");
    expect(options?.body).toBe('{"type":"file"}');
    expect(result).toEqual({ type: "file", recipients_count: 1 });
  });

  it("TS-22 deprecados fuera y endpoints nuevos", () => {
    expect("getEventParticipants" in EventService).toBe(false);
    expect("createVotingConfig" in DistributedVotingService).toBe(false);
    expect("generateAssignments" in DistributedVotingService).toBe(false);
    expect("GENERATE_ASSIGNMENTS" in API_CONFIG.ENDPOINTS).toBe(false);
    expect(API_CONFIG.ENDPOINTS.EVENT_REMINDERS("e-1")).toBe("/api/v1/events/e-1/reminders");
    expect(API_CONFIG.ENDPOINTS.VOTING_CONFIG_PREVIEW("e-1")).toBe("/api/v1/events/e-1/voting-config/preview");
  });
});

describe("NotificationService (S-018)", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  const n1 = {
    id: "n-1",
    type: "stage_changed" as const,
    data: { stage: "voting", can_vote: true, assigned_count: 3, deadline: "2026-10-20" },
    event: { id: "e-1", name: "Cúmulos 2026", stage: "voting" as const },
    read_at: null,
    created_at: "2026-10-09T10:00:00Z",
  };

  it("TS-1 listar (panel)", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: [n1], unread_count: 2, next_cursor: null });
    const page = await NotificationService.list({ limit: 10 });
    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/notifications?limit=10");
    expect(page).toEqual({ notifications: [n1], unread_count: 2, next_cursor: null });
  });

  it("TS-2 listar con cursor tal cual, codificado", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: [], unread_count: 0, next_cursor: null });
    await NotificationService.list({ limit: 20, before: "2026-09-30T08:15:30.000123Z" });
    expect(mockedApiRequest).toHaveBeenCalledWith(
      "/api/v1/notifications?limit=20&before=2026-09-30T08%3A15%3A30.000123Z"
    );
  });

  it("TS-3 contador", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: { unread_count: 2 } });
    await expect(NotificationService.unreadCount()).resolves.toBe(2);
    expect(mockedApiRequest).toHaveBeenCalledWith("/api/v1/notifications/unread-count");
  });

  it("TS-4 marcar una", async () => {
    mockedApiRequest.mockResolvedValueOnce({
      data: { id: "n-1", read_at: "2026-10-09T12:00:00Z" },
      code: "NOTIFICATION_READ",
    });
    const result = await NotificationService.markRead("n-1");
    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/notifications/n-1/read");
    expect(options?.method).toBe("PATCH");
    expect(result).toEqual({ id: "n-1", read_at: "2026-10-09T12:00:00Z" });
  });

  it("TS-5 marcar todas", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: { updated: 3 }, code: "NOTIFICATIONS_READ" });
    const result = await NotificationService.markAllRead();
    const [url, options] = mockedApiRequest.mock.calls[0];
    expect(url).toBe("/api/v1/notifications/read-all");
    expect(options?.method).toBe("POST");
    expect(result).toEqual({ updated: 3 });
  });

  it("TS-6 el error del listado se propaga", async () => {
    mockedApiRequest.mockRejectedValueOnce(
      new ApiError({ status: 500, body: { error: "Failed to retrieve notifications", code: "RETRIEVAL_ERROR" } })
    );
    await expect(NotificationService.list({ limit: 10 })).rejects.toMatchObject({
      status: 500,
      code: "RETRIEVAL_ERROR",
    });
  });
});

describe("EventService: color de portada (S-021)", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("TS-3: toEvent normaliza cover_color", async () => {
    const colorOf = async (raw: unknown) => {
      mockedApiRequest.mockResolvedValueOnce({ data: { ...detail, cover_color: raw } });
      return (await EventService.getEventById("e-1"))?.cover_color;
    };
    expect(await colorOf("mint")).toBe("mint");
    expect(await colorOf(undefined)).toBe("lavender");
    expect(await colorOf("red")).toBe("lavender");
    expect(await colorOf("#ff0000")).toBe("lavender");
  });

  it("TS-4: createEvent envía cover_color en el POST", async () => {
    jest.spyOn(console, "log").mockImplementation(() => undefined);
    mockedApiRequest.mockResolvedValue({ event: { id: "e-9" }, code: "EVENT_CREATED" });
    await EventService.createEvent(
      { name: "Concurso de afiches", description: "Diseña el afiche del festival", organizer: "", max_participants: 20, cover_color: "mint", category: "other" },
      new Date(2026, 9, 5)
    );
    const [, options] = mockedApiRequest.mock.calls[0] as [string, RequestInit];
    expect(JSON.parse(options.body as string)).toMatchObject({ cover_color: "mint" });
  });

  it("TS-4: updateEvent envía solo el color cuando es lo único que cambió", async () => {
    mockedApiRequest.mockResolvedValue({ data: { ...detail, cover_color: "sky" }, code: "EVENT_UPDATED" });
    const event = await EventService.updateEvent("e-1", { cover_color: "sky" });
    const [url, options] = mockedApiRequest.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/events/e-1");
    expect(options.method).toBe("PATCH");
    expect(options.body).toBe('{"cover_color":"sky"}');
    expect(event.cover_color).toBe("sky");
  });
});

describe("GoogleAuthService (#646)", () => {
  afterEach(() => {
    jest.restoreAllMocks();
    jest.clearAllMocks();
  });

  it("[646-AC-01] registering with Google writes neither the chosen name nor the email to the console", async () => {
    const log = jest.spyOn(console, "log").mockImplementation(() => undefined);
    const info = jest.spyOn(console, "info").mockImplementation(() => undefined);
    mockedApiRequest.mockResolvedValue({
      token: "jwt-token",
      user: { id: "u-1", email: "ana@example.com", username: "Ana Elegida", email_verified: true },
    });
    const result = await GoogleAuthService.register("google-token", "Ana Elegida");
    expect(result.user).toMatchObject({ id: "u-1", name: "Ana Elegida", email: "ana@example.com" });
    const written = [...log.mock.calls, ...info.mock.calls]
      .map((args) => args.map((a) => (typeof a === "string" ? a : JSON.stringify(a))).join(" "))
      .join("\n");
    expect(written).not.toContain("Ana Elegida");
    expect(written).not.toContain("ana@example.com");
    expect(written).not.toContain("google-token");
  });
});

describe("private events", () => {
  afterEach(() => {
    jest.clearAllMocks();
  });

  it("[EXP-09] maps the visibility and the invitation code of the detail; a missing visibility is public", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: { id: "e-1", name: "Privado", visibility: "private", invitation_code: "abc_123" } });
    const event = await EventService.getEventById("e-1");
    expect(event?.visibility).toBe("private");
    expect(event?.invitation_code).toBe("abc_123");

    mockedApiRequest.mockResolvedValueOnce({ data: { id: "e-2", name: "Público" } });
    const other = await EventService.getEventById("e-2");
    expect(other?.visibility).toBe("public");
    expect(other).not.toHaveProperty("invitation_code");
  });

  it("[EXP-09] the detail, the results and the registration carry the invitation code as a header, only when there is one", async () => {
    mockedApiRequest.mockResolvedValue({ data: { id: "e-1" } });
    await EventService.getEventById("e-1", "abc_123");
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1", {
      headers: { "X-Invitation-Code": "abc_123" },
    });
    await EventService.getEventById("e-1");
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1", { headers: {} });

    await DistributedVotingService.getDistributedResults("e-1", "abc_123");
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/distributed-results", {
      headers: { "X-Invitation-Code": "abc_123" },
    });

    await EventService.registerForEvent("e-1", "abc_123");
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/register", {
      method: "POST",
      headers: { "X-Invitation-Code": "abc_123" },
    });
  });

  it("[EVE-02] the list and my events carry the visibility", async () => {
    mockedApiRequest.mockResolvedValueOnce({ data: [{ id: "e-1", visibility: "private" }] });
    const mine = await UserService.getMyEvents("u-1");
    expect(mine[0].visibility).toBe("private");
  });

  it("[EVE-19] lists, adds and removes invitees, and regenerates the link", async () => {
    const body = {
      data: [
        { id: "i-1", email: "ana@example.com", invited_at: "2026-12-01T10:00:00Z", notified: true, notified_at: "2026-12-01T10:00:05Z" },
        { id: "i-2", email: "bruno@example.com", invited_at: "2026-12-02T10:00:00Z", notified: false, notified_at: null },
      ],
      max: 200,
      visibility: "private",
    };
    const expected = {
      invitations: [
        { id: "i-1", email: "ana@example.com", invited_at: "2026-12-01T10:00:00Z", notified: true, notified_at: "2026-12-01T10:00:05Z" },
        { id: "i-2", email: "bruno@example.com", invited_at: "2026-12-02T10:00:00Z", notified: false, notified_at: null },
      ],
      max: 200,
    };
    mockedApiRequest.mockResolvedValue(body);

    expect(await InvitationService.list("e-1")).toEqual(expected);
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/invitations");

    expect(await InvitationService.add("e-1", ["bruno@example.com"])).toEqual(expected);
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/invitations", {
      method: "POST",
      body: JSON.stringify({ emails: ["bruno@example.com"] }),
    });

    expect(await InvitationService.remove("e-1", "i-3")).toEqual(expected);
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/invitations/i-3", { method: "DELETE" });

    mockedApiRequest.mockResolvedValueOnce({ data: { invitation_code: "new_code" } });
    expect(await InvitationService.regenerateCode("e-1")).toBe("new_code");
    expect(mockedApiRequest).toHaveBeenLastCalledWith("/api/v1/events/e-1/invitation-code", { method: "POST" });
  });
});
