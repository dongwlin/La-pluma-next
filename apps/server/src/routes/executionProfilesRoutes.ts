import { Router } from 'express';
import { asyncHandler } from '../utils/apiHelper.ts';
import type { ApiResponseWriter } from '../utils/apiHelper.ts';
import type { ExecutionProfilesRequest } from '../controllers/executionProfilesController.ts';
import * as executionProfilesController from '../controllers/executionProfilesController.ts';

const router = Router();

router.get('/execution-profiles', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.readExecutionProfiles));
router.put('/execution-profiles', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.saveExecutionProfiles));
router.post('/execution-profiles/active', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.setActiveExecutionProfile));
router.post('/execution-profiles/profiles', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.createExecutionProfileAction));
router.delete('/execution-profiles/profiles/:profileId', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.deleteExecutionProfileAction));
router.get('/execution-profiles/import-candidates', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.listExecutionProfileImportCandidates));
router.post('/execution-profiles/import', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.importExecutionProfile));
router.post('/execution-profiles/plans/:planId/execute', asyncHandler<ExecutionProfilesRequest, ApiResponseWriter>(executionProfilesController.executeExecutionPlan));

export default router;
