import { Router } from 'express';
import { asyncHandler } from '../utils/apiHelper.ts';
import type { ApiResponseWriter } from '../utils/apiHelper.ts';
import {
  createCopilotFileHandler
} from '../controllers/copilotFileController.ts';
import type { CopilotFileRequest } from '../controllers/copilotFileController.ts';

export function createCopilotFilesRouter(): Router {
  const router = Router();
  router.post(
    '/',
    asyncHandler<CopilotFileRequest, ApiResponseWriter>(createCopilotFileHandler())
  );
  return router;
}
