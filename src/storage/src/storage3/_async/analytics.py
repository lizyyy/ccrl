from typing import TYPE_CHECKING, List, Optional

from httpx import QueryParams

from ..exceptions import AnalyticsCatalogError
from ..types import (
    AnalyticsBucket,
    AnalyticsBucketDeleteResponse,
    AnalyticsBucketsParser,
    SortColumn,
    SortOrder,
)
from .request import AsyncRequestBuilder

if TYPE_CHECKING:
    from pyiceberg.catalog.rest import RestCatalog


class AsyncStorageAnalyticsClient:
    def __init__(self, request: AsyncRequestBuilder) -> None:
        self._request = request

    async def create(self, bucket_name: str) -> AnalyticsBucket:
        body = {"name": bucket_name}
        data = await self._request.send(http_method="POST", path=["bucket"], body=body)
        return AnalyticsBucket.model_validate_json(data.content)

    async def list(
        self,
        limit: Optional[int] = None,
        offset: Optional[int] = None,
        sort_column: Optional[SortColumn] = None,
        sort_order: Optional[SortOrder] = None,
        search: Optional[str] = None,
    ) -> List[AnalyticsBucket]:
        params = dict(
            limit=limit,
            offset=offset,
            sort_column=sort_column,
            sort_order=sort_order,
            search=search,
        )
        filtered_params = QueryParams(
            **{k: v for k, v in params.items() if v is not None}
        )
        data = await self._request.send(
            http_method="GET", path=["bucket"], query_params=filtered_params
        )
        return AnalyticsBucketsParser.validate_json(data.content)

    async def delete(self, bucket_name: str) -> AnalyticsBucketDeleteResponse:
        data = await self._request.send(
            http_method="DELETE", path=["bucket", bucket_name]
        )
        return AnalyticsBucketDeleteResponse.model_validate_json(data.content)

    def catalog(
        self, catalog_name: str, access_key_id: str, secret_access_key: str
    ) -> "RestCatalog":
        try:
            from pyiceberg.catalog.rest import RestCatalog
        except ImportError as err:
            raise AnalyticsCatalogError(
                "The pyiceberg package is required for storage analytics catalog support. "
                "Install it with:  pip install 'supabase[iceberg]'"
            ) from err

        catalog_uri = self._request._base_url
        s3_endpoint = self._request._base_url.parent.joinpath("s3")
        service_key = self._request.headers.get("apiKey")
        if not service_key:
            raise AnalyticsCatalogError(
                "An apiKey must be provided in the storage client headers to use "
                "the analytics catalog. Initialise the client with "
                "{'apiKey': '<your-key>'} in the headers argument."
            )
        return RestCatalog(
            catalog_name,
            warehouse=catalog_name,
            uri=str(catalog_uri),
            token=service_key,
            **{
                "py-io-impl": "pyiceberg.io.pyarrow.PyArrowFileIO",
                "s3.endpoint": str(s3_endpoint),
                "s3.access-key-id": access_key_id,
                "s3.secret-access-key": secret_access_key,
                "s3.force-virtual-addressing": "False",
            },
        )
